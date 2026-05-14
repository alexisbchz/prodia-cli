package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/huh/spinner"
	"github.com/charmbracelet/lipgloss"
	"github.com/urfave/cli/v3"

	"github.com/alexisbchz/prodia-cli/internal/config"
	"github.com/alexisbchz/prodia-cli/internal/prodia"
	"github.com/alexisbchz/prodia-cli/internal/ui"
)

func generateCommand() *cli.Command {
	return &cli.Command{
		Name:    "generate",
		Aliases: []string{"gen", "g"},
		Usage:   "submit a Prodia job and save its output",
		Description: "Submit a Prodia v2 job. With no flags this launches an interactive\n" +
			"form. Pass --type and --prompt for non-interactive use; ideal for scripts.",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "type",
				Aliases: []string{"t"},
				Usage:   "Prodia job type (see `prodia types`)",
			},
			&cli.StringFlag{
				Name:    "prompt",
				Aliases: []string{"p"},
				Usage:   "text prompt (use \"-\" to read from stdin)",
			},
			&cli.StringFlag{
				Name:    "negative-prompt",
				Aliases: []string{"n"},
				Usage:   "negative prompt (optional)",
			},
			&cli.IntFlag{
				Name:    "steps",
				Aliases: []string{"s"},
				Usage:   "inference steps (model-dependent; FLUX schnell typically 1–4)",
			},
			&cli.Float64Flag{
				Name:  "cfg-scale",
				Usage: "classifier-free guidance scale (optional)",
			},
			&cli.IntFlag{
				Name:  "seed",
				Usage: "random seed (optional)",
			},
			&cli.StringFlag{
				Name:    "output",
				Aliases: []string{"o"},
				Usage:   "output path (extension picks the format: .jpg .png .webp .mp4). Use \"-\" for stdout",
				Value:   "out.jpg",
			},
			&cli.StringFlag{
				Name:  "accept",
				Usage: "force a specific accept media type (application/json, image/jpeg, image/png, image/webp, video/mp4)",
			},
			&cli.StringFlag{
				Name:  "config",
				Usage: "raw JSON config object; merged on top of the flag-derived config",
			},
			&cli.StringSliceFlag{
				Name:  "input",
				Usage: "path to an input file (e.g. for img2img); may repeat",
			},
			&cli.IntFlag{
				Name:  "max-retries",
				Usage: "max 429 retries",
				Value: prodia.DefaultMaxRetries,
			},
			&cli.IntFlag{
				Name:  "max-errors",
				Usage: "max non-2xx errors before giving up",
				Value: prodia.DefaultMaxErrors,
			},
			&cli.BoolFlag{
				Name:    "yes",
				Aliases: []string{"y"},
				Usage:   "skip interactive prompts; fail if required values are missing",
			},
			&cli.BoolFlag{
				Name:  "open",
				Usage: "open the output file when done (macOS/Linux)",
			},
		},
		Action: runGenerate,
	}
}

func runGenerate(ctx context.Context, cmd *cli.Command) error {
	// --- 1. Resolve auth -----------------------------------------------------
	r, err := config.Resolve()
	if err != nil {
		return err
	}
	if !r.HasToken {
		ui.Errorf(os.Stderr, "no Prodia token found — run %s or set %s",
			ui.Code.Render("prodia auth login"), ui.Code.Render("PRODIA_TOKEN"))
		return cli.Exit("", 1)
	}

	// --- 2. Gather params (CLI flags → optional interactive fill) -----------
	params, err := collectParams(cmd)
	if err != nil {
		return err
	}

	// --- 3. Build the Prodia job --------------------------------------------
	cfg, err := buildJobConfig(params)
	if err != nil {
		return err
	}
	job := prodia.Job{Type: params.Type, Config: cfg}

	inputs, err := loadInputs(params.InputPaths)
	if err != nil {
		return err
	}

	accept := prodia.Accept(params.Accept)
	if accept == "" {
		accept = acceptForExt(params.Output)
	}

	// --- 4. Show what we're about to do -------------------------------------
	ui.PrintBanner(os.Stdout)
	fmt.Println(ui.Panel.Render(renderJobSummary(params, accept)))
	fmt.Println()

	// --- 5. Run the job with a live spinner ---------------------------------
	opts := []prodia.Option{
		prodia.WithMaxRetries(int(cmd.Int("max-retries"))),
		prodia.WithMaxErrors(int(cmd.Int("max-errors"))),
	}
	if r.BaseURL != "" {
		opts = append(opts, prodia.WithBaseURL(r.BaseURL))
	}
	client := prodia.New(r.Token, opts...)

	var resp *prodia.Response
	start := time.Now()

	action := func() {
		resp, err = client.Run(ctx, job, prodia.JobOptions{
			Accept: accept,
			Inputs: inputs,
		})
	}

	if ui.IsTTY() && !cmd.Bool("no-banner") {
		serr := spinner.New().
			Title(" generating " + params.Type + " …").
			Type(spinner.Dots).
			Action(action).
			Run()
		if serr != nil {
			// Spinner errors shouldn't mask the underlying err.
			if err == nil {
				err = serr
			}
		}
	} else {
		action()
	}
	if err != nil {
		return renderProdiaError(err)
	}

	// --- 6. Write the output ------------------------------------------------
	if err := writeOutput(params.Output, resp.Output); err != nil {
		return err
	}

	// --- 7. Pretty success summary ------------------------------------------
	took := time.Since(start)
	fmt.Println(ui.Panel.Render(renderSuccess(params, resp, took)))

	if cmd.Bool("open") && params.Output != "-" {
		_ = openFile(params.Output)
	}
	return nil
}

// ---------------------------------------------------------------------------
// param collection
// ---------------------------------------------------------------------------

type genParams struct {
	Type           string
	Prompt         string
	NegativePrompt string
	Steps          int
	CFGScale       float64
	Seed           int
	HasSeed        bool
	Output         string
	OutputExplicit bool // user passed --output; don't overwrite the default based on modality
	Accept         string
	RawConfig      string
	InputPaths     []string
}

func collectParams(cmd *cli.Command) (*genParams, error) {
	p := &genParams{
		Type:           cmd.String("type"),
		Prompt:         cmd.String("prompt"),
		NegativePrompt: cmd.String("negative-prompt"),
		Steps:          int(cmd.Int("steps")),
		CFGScale:       cmd.Float64("cfg-scale"),
		Output:         cmd.String("output"),
		OutputExplicit: cmd.IsSet("output"),
		Accept:         cmd.String("accept"),
		RawConfig:      cmd.String("config"),
		InputPaths:     cmd.StringSlice("input"),
	}
	if cmd.IsSet("seed") {
		p.Seed = int(cmd.Int("seed"))
		p.HasSeed = true
	}

	// prompt = "-" reads from stdin
	if p.Prompt == "-" {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("reading prompt from stdin: %w", err)
		}
		p.Prompt = strings.TrimSpace(string(b))
	}

	// If --yes is set, require type+prompt and skip the form.
	if cmd.Bool("yes") {
		if p.Type == "" {
			return nil, errors.New("--type is required with --yes")
		}
		if p.Prompt == "" {
			return nil, errors.New("--prompt is required with --yes")
		}
		return p, nil
	}

	// Decide whether to launch the interactive form. We launch it when the
	// caller didn't supply the two minimum fields (type + prompt).
	needsForm := p.Type == "" || p.Prompt == ""
	if needsForm && ui.IsTTY() {
		if err := promptForm(p); err != nil {
			return nil, err
		}
	} else if needsForm {
		// non-TTY and no flags — produce a useful error rather than hang.
		return nil, errors.New("--type and --prompt are required when stdin is not a terminal")
	}

	return p, nil
}

func promptForm(p *genParams) error {
	// Phase 1: pick the job type. We need to know this before the output
	// field can list the right file extensions / default filename.
	if p.Type == "" {
		if err := promptType(p); err != nil {
			return err
		}
	}

	m := modalityFor(p.Type)

	// If the user didn't explicitly pass --output, set the default to match
	// the modality (e.g. out.mp4 for a video job, out.jpg for image).
	if !p.OutputExplicit {
		p.Output = defaultOutputFor(m)
	}

	// Phase 2: everything else — prompt, optional params, output.
	stepsStr := ""
	if p.Steps > 0 {
		stepsStr = strconv.Itoa(p.Steps)
	}
	seedStr := ""
	if p.HasSeed {
		seedStr = strconv.Itoa(p.Seed)
	}
	cfgStr := ""
	if p.CFGScale > 0 {
		cfgStr = strconv.FormatFloat(p.CFGScale, 'f', -1, 64)
	}

	exts := extensionsFor(m)
	extHint := strings.Join(exts, " ")

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewText().
				Title("Prompt").
				CharLimit(2000).
				Placeholder("puppies in a cloud, 4k").
				Value(&p.Prompt).
				Validate(func(s string) error {
					if strings.TrimSpace(s) == "" {
						return errors.New("required")
					}
					return nil
				}),
			huh.NewText().
				Title("Negative prompt").
				Description("optional — what to avoid").
				CharLimit(1000).
				Value(&p.NegativePrompt),
		),
		huh.NewGroup(
			huh.NewInput().
				Title("Steps").
				Description("optional — leave blank for model default").
				Prompt("› ").
				Placeholder("e.g. 4 for schnell, 25 for dev").
				Value(&stepsStr).
				Validate(optionalInt(1, 200, "steps")),
			huh.NewInput().
				Title("CFG scale").
				Description("optional — guidance strength").
				Prompt("› ").
				Value(&cfgStr).
				Validate(optionalFloat(0, 50, "cfg-scale")),
			huh.NewInput().
				Title("Seed").
				Description("optional — for reproducibility").
				Prompt("› ").
				Value(&seedStr).
				Validate(optionalInt(0, 1<<31-1, "seed")),
		),
		huh.NewGroup(
			huh.NewInput().
				Title("Output path").
				Prompt("› ").
				Description("extension picks the format: "+extHint).
				Value(&p.Output).
				Validate(validateOutputPath(exts)),
		),
	)
	if err := form.Run(); err != nil {
		return err
	}

	if stepsStr != "" {
		p.Steps, _ = strconv.Atoi(stepsStr)
	}
	if cfgStr != "" {
		p.CFGScale, _ = strconv.ParseFloat(cfgStr, 64)
	}
	if seedStr != "" {
		p.Seed, _ = strconv.Atoi(seedStr)
		p.HasSeed = true
	}
	return nil
}

// promptType runs the type-selection form (with optional custom-type input).
// Split out from promptForm so the rest of the form can react to the choice.
func promptType(p *genParams) error {
	options := make([]huh.Option[string], 0, len(prodia.KnownJobTypes)+1)
	for _, t := range prodia.KnownJobTypes {
		options = append(options, huh.NewOption(t.Label+"  ("+t.Type+")", t.Type))
	}
	options = append(options, huh.NewOption("custom — type my own", "__custom"))

	// Sensible default highlight.
	p.Type = "inference.flux-fast.schnell.txt2img.v2"
	customType := ""

	err := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Job type").
				Description("Pick a model. "+ui.Muted.Render("the API accepts any string — choose \"custom\" to type your own.")).
				Options(options...).
				Value(&p.Type),
		),
		huh.NewGroup(
			huh.NewInput().
				Title("Custom job type").
				Prompt("› ").
				Placeholder("e.g. inference.flux.dev.txt2img.v1").
				Value(&customType).
				Validate(func(s string) error {
					if strings.TrimSpace(s) == "" {
						return errors.New("required")
					}
					return nil
				}),
		).WithHideFunc(func() bool { return p.Type != "__custom" }),
	).Run()
	if err != nil {
		return err
	}
	if p.Type == "__custom" {
		p.Type = strings.TrimSpace(customType)
	}
	return nil
}

// modalityFor classifies a Prodia job type as "image" or "video" based on
// substrings in the type string. Unknown types fall back to "image" — that's
// the dominant modality and lets users with custom types still pick a sane
// output extension.
func modalityFor(jobType string) string {
	t := strings.ToLower(jobType)
	switch {
	case strings.Contains(t, "txt2vid"),
		strings.Contains(t, "img2vid"),
		strings.Contains(t, "vid2vid"):
		return "video"
	default:
		return "image"
	}
}

func extensionsFor(modality string) []string {
	switch modality {
	case "video":
		return []string{".mp4"}
	default:
		return []string{".jpg", ".jpeg", ".png", ".webp"}
	}
}

func defaultOutputFor(modality string) string {
	if modality == "video" {
		return "out.mp4"
	}
	return "out.jpg"
}

func validateOutputPath(allowed []string) func(string) error {
	return func(s string) error {
		s = strings.TrimSpace(s)
		if s == "" {
			return errors.New("required")
		}
		// `-` means write to stdout — bypass extension checking.
		if s == "-" {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(s))
		if ext == "" {
			return fmt.Errorf("missing extension — try one of %s", strings.Join(allowed, " "))
		}
		for _, a := range allowed {
			if ext == a {
				return nil
			}
		}
		return fmt.Errorf("%s isn't valid here — expected %s", ext, strings.Join(allowed, " "))
	}
}

func optionalInt(min, max int, name string) func(string) error {
	return func(s string) error {
		s = strings.TrimSpace(s)
		if s == "" {
			return nil
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			return fmt.Errorf("%s must be an integer", name)
		}
		if n < min || n > max {
			return fmt.Errorf("%s must be between %d and %d", name, min, max)
		}
		return nil
	}
}

func optionalFloat(min, max float64, name string) func(string) error {
	return func(s string) error {
		s = strings.TrimSpace(s)
		if s == "" {
			return nil
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return fmt.Errorf("%s must be a number", name)
		}
		if f < min || f > max {
			return fmt.Errorf("%s must be between %g and %g", name, min, max)
		}
		return nil
	}
}

// ---------------------------------------------------------------------------
// job config building
// ---------------------------------------------------------------------------

func buildJobConfig(p *genParams) (map[string]any, error) {
	cfg := map[string]any{}
	if p.Prompt != "" {
		cfg["prompt"] = p.Prompt
	}
	if p.NegativePrompt != "" {
		cfg["negative_prompt"] = p.NegativePrompt
	}
	if p.Steps > 0 {
		cfg["steps"] = p.Steps
	}
	if p.CFGScale > 0 {
		cfg["cfg_scale"] = p.CFGScale
	}
	if p.HasSeed {
		cfg["seed"] = p.Seed
	}
	if p.RawConfig != "" {
		var extra map[string]any
		if err := json.Unmarshal([]byte(p.RawConfig), &extra); err != nil {
			return nil, fmt.Errorf("--config must be a JSON object: %w", err)
		}
		// raw config wins over scalar flags — power-users opting in.
		for k, v := range extra {
			cfg[k] = v
		}
	}
	return cfg, nil
}

func loadInputs(paths []string) ([]prodia.Input, error) {
	out := make([]prodia.Input, 0, len(paths))
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("reading input %s: %w", p, err)
		}
		out = append(out, prodia.Input{
			Filename:    filepath.Base(p),
			ContentType: contentTypeForExt(p),
			Data:        data,
		})
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// output handling
// ---------------------------------------------------------------------------

func writeOutput(path string, data []byte) error {
	if path == "-" {
		_, err := os.Stdout.Write(data)
		return err
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, data, 0o644)
}

func acceptForExt(path string) prodia.Accept {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return prodia.AcceptPNG
	case ".webp":
		return prodia.AcceptWebP
	case ".mp4":
		return prodia.AcceptMP4
	case ".json":
		return prodia.AcceptJSON
	default:
		return prodia.AcceptJPEG
	}
}

func contentTypeForExt(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".mp4":
		return "video/mp4"
	default:
		return "image/jpeg"
	}
}

// ---------------------------------------------------------------------------
// rendering
// ---------------------------------------------------------------------------

func renderJobSummary(p *genParams, accept prodia.Accept) string {
	lines := []string{
		ui.Title.Render("ready to generate"),
		"",
		ui.KV("type", p.Type),
		ui.KV("prompt", truncate(p.Prompt, 64)),
	}
	if p.NegativePrompt != "" {
		lines = append(lines, ui.KV("negative", truncate(p.NegativePrompt, 64)))
	}
	if p.Steps > 0 {
		lines = append(lines, ui.KV("steps", strconv.Itoa(p.Steps)))
	}
	if p.CFGScale > 0 {
		lines = append(lines, ui.KV("cfg", strconv.FormatFloat(p.CFGScale, 'f', -1, 64)))
	}
	if p.HasSeed {
		lines = append(lines, ui.KV("seed", strconv.Itoa(p.Seed)))
	}
	lines = append(lines,
		ui.KV("output", p.Output),
		ui.KV("accept", string(accept)),
	)
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func renderSuccess(p *genParams, resp *prodia.Response, took time.Duration) string {
	out := p.Output
	if out == "-" {
		out = ui.Muted.Render("(stdout)")
	} else if abs, err := filepath.Abs(out); err == nil {
		out = abs
	}

	size := humanBytes(len(resp.Output))

	lines := []string{
		ui.OK.Render("✓ done"),
		"",
		ui.KV("saved", out),
		ui.KV("size", size),
		ui.KV("media", resp.MediaType),
		ui.KV("elapsed", fmt.Sprintf("%.2fs server / %.2fs wall", resp.Job.Metrics.Elapsed, took.Seconds())),
		ui.KV("job id", resp.Job.ID),
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func renderProdiaError(err error) error {
	var ue *prodia.UserError
	var ce *prodia.CapacityError
	var br *prodia.BadResponseError
	var ae *prodia.AuthError
	switch {
	case errors.As(err, &ae):
		ui.Errorf(os.Stderr, "%s", err.Error())
		ui.Infof(os.Stderr, "your token may be invalid — try %s", ui.Code.Render("prodia auth login"))
	case errors.As(err, &ce):
		ui.Errorf(os.Stderr, "%s", err.Error())
		ui.Infof(os.Stderr, "the API is at capacity for your token — retry shortly")
	case errors.As(err, &ue):
		ui.Errorf(os.Stderr, "%s", err.Error())
	case errors.As(err, &br):
		ui.Errorf(os.Stderr, "bad response from prodia: %s", err.Error())
	default:
		ui.Errorf(os.Stderr, "%s", err.Error())
	}
	return cli.Exit("", 1)
}

// ---------------------------------------------------------------------------
// small helpers
// ---------------------------------------------------------------------------

func truncate(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}

func humanBytes(n int) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for x := int64(n) / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
