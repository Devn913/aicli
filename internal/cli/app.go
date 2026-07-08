// Package cli provides the Bubble Tea terminal user interface.
package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Devn913/aicli/internal/agent"
	"github.com/Devn913/aicli/internal/chat"
	"github.com/Devn913/aicli/internal/config"
	"github.com/Devn913/aicli/internal/editing"
	"github.com/Devn913/aicli/internal/providers"
	"github.com/Devn913/aicli/internal/tools"
	"github.com/Devn913/aicli/pkg/types"
)

// --- styles ---

var (
	styleUser      = lipgloss.NewStyle().Foreground(lipgloss.Color("86")).Bold(true)
	styleAssistant = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	styleSystem    = lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Italic(true)
	styleTool      = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	styleError     = lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Bold(true)
	styleBorder    = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("62"))
	styleStatus = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241")).
			Padding(0, 1)
	styleTitle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("86")).
			Bold(true)
)

// --- messages ---

type streamTokenMsg string
type streamDoneMsg struct{ err error }
type agentEventMsg agent.Event
type errorMsg error

// --- model ---

// mode is the current UI mode.
type mode int

const (
	modeChat  mode = iota
	modeAgent
)

// Model is the root Bubble Tea model.
type Model struct {
	cfg      *config.Config
	provider providers.Provider
	session  *chat.Session
	toolReg  *tools.Registry
	checkMgr *editing.CheckpointManager

	viewport viewport.Model
	textarea textarea.Model
	spinner  spinner.Model

	history  []string // rendered message lines
	width    int
	height   int
	mode     mode
	loading  bool
	context  []string // files added via /add
	tokenUsage types.TokenUsage
	statusMsg  string
	cancelFn   context.CancelFunc
}

// New creates the root model.
func New(cfg *config.Config, p providers.Provider) *Model {
	ti := textarea.New()
	ti.Placeholder = "Ask anything... (/help for commands)"
	ti.Focus()
	ti.SetHeight(3)
	ti.CharLimit = 0

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("86"))

	vp := viewport.New(80, 20)

	sessionID := fmt.Sprintf("session-%d", os.Getpid())
	_, opts, _ := cfg.ActiveProvider()
	session := chat.NewSession(sessionID, p, opts.MaxTokens, opts.Temperature)

	toolReg := tools.New()
	checkDir := ".aicli/checkpoints"

	return &Model{
		cfg:      cfg,
		provider: p,
		session:  session,
		toolReg:  toolReg,
		checkMgr: editing.NewCheckpointManager(checkDir),
		viewport: vp,
		textarea: ti,
		spinner:  sp,
	}
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		textarea.Blink,
		m.spinner.Tick,
	)
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.viewport.Width = msg.Width
		m.viewport.Height = msg.Height - 8
		m.textarea.SetWidth(msg.Width - 2)

	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC:
			if m.cancelFn != nil {
				m.cancelFn()
			}
			return m, tea.Quit
		case tea.KeyEnter:
			if !msg.Alt {
				return m, m.handleSubmit()
			}
		}

	case streamTokenMsg:
		m.appendToLast(string(msg))
		m.viewport.SetContent(strings.Join(m.history, "\n"))
		m.viewport.GotoBottom()
		return m, nil

	case streamDoneMsg:
		m.loading = false
		if msg.err != nil {
			m.appendHistory(styleError.Render("Error: "+msg.err.Error()))
		}
		usage := m.session.TokenUsage()
		m.statusMsg = fmt.Sprintf("tokens: %d in / %d out", usage.InputTokens, usage.OutputTokens)
		m.viewport.GotoBottom()
		return m, nil

	case agentEventMsg:
		return m, m.handleAgentEvent(agent.Event(msg))

	case errorMsg:
		m.loading = false
		m.appendHistory(styleError.Render("Error: " + msg.Error()))
		return m, nil

	case spinner.TickMsg:
		if m.loading {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			cmds = append(cmds, cmd)
		}
	}

	// Update sub-components
	var taCmd, vpCmd tea.Cmd
	m.textarea, taCmd = m.textarea.Update(msg)
	m.viewport, vpCmd = m.viewport.Update(msg)
	cmds = append(cmds, taCmd, vpCmd)

	return m, tea.Batch(cmds...)
}

// View implements tea.Model.
func (m *Model) View() string {
	if m.width == 0 {
		return "Loading..."
	}

	// Title bar
	provName, opts, _ := m.cfg.ActiveProvider()
	title := styleTitle.Render("⚡ aicli") + styleStatus.Render(
		fmt.Sprintf("│ %s / %s │ %s", provName, opts.Model, m.statusMsg),
	)

	// Viewport (conversation)
	conv := styleBorder.
		Width(m.width - 2).
		Height(m.height - 8).
		Render(m.viewport.View())

	// Input area
	var inputLabel string
	if m.loading {
		inputLabel = m.spinner.View() + " thinking..."
	} else {
		inputLabel = styleUser.Render("> ")
	}

	input := styleBorder.Width(m.width - 2).Render(
		inputLabel + "\n" + m.textarea.View(),
	)

	// Context indicator
	var ctxLine string
	if len(m.context) > 0 {
		ctxLine = styleSystem.Render(fmt.Sprintf("context: %s", strings.Join(m.context, ", "))) + "\n"
	}

	return title + "\n" + conv + "\n" + ctxLine + input
}

// --- handlers ---

func (m *Model) handleSubmit() tea.Cmd {
	input := strings.TrimSpace(m.textarea.Value())
	m.textarea.Reset()

	if input == "" {
		return nil
	}

	// Handle slash commands
	if strings.HasPrefix(input, "/") {
		return m.handleSlashCommand(input)
	}

	// Regular chat
	m.appendHistory(styleUser.Render("You: ") + input)
	m.session.AddMessage(types.Message{Role: types.RoleUser, Content: m.buildContextualMessage(input)})
	m.loading = true
	m.appendHistory(styleAssistant.Render("Assistant: "))

	return m.streamResponse()
}

func (m *Model) handleSlashCommand(input string) tea.Cmd {
	parts := strings.Fields(input)
	cmd := parts[0]
	args := parts[1:]

	switch cmd {
	case "/help":
		help := `Available commands:
  /add <file>      Add file to context
  /drop <file>     Remove file from context
  /model <name>    Switch model
  /undo            Restore last checkpoint
  /diff            Show git diff
  /commit [msg]    Git commit AI changes
  /tokens          Show token usage
  /cost            Show session cost
  /clear           Clear conversation history
  /agent <task>    Run autonomous agent task
  /exit, /quit     Exit aicli`
		m.appendHistory(styleSystem.Render(help))

	case "/add":
		if len(args) > 0 {
			m.context = append(m.context, args[0])
			m.appendHistory(styleSystem.Render(fmt.Sprintf("✓ added %s to context", args[0])))
		}

	case "/drop":
		if len(args) > 0 {
			newCtx := m.context[:0]
			for _, f := range m.context {
				if f != args[0] {
					newCtx = append(newCtx, f)
				}
			}
			m.context = newCtx
			m.appendHistory(styleSystem.Render(fmt.Sprintf("✓ removed %s from context", args[0])))
		}

	case "/clear":
		m.history = nil
		m.session = chat.NewSession(fmt.Sprintf("session-%d", os.Getpid()), m.provider,
			func() int {
				_, opts, _ := m.cfg.ActiveProvider()
				return opts.MaxTokens
			}(),
			func() float64 {
				_, opts, _ := m.cfg.ActiveProvider()
				return opts.Temperature
			}(),
		)
		m.appendHistory(styleSystem.Render("conversation cleared"))

	case "/tokens":
		usage := m.session.TokenUsage()
		m.appendHistory(styleSystem.Render(fmt.Sprintf(
			"tokens: %d input / %d output / %d total",
			usage.InputTokens, usage.OutputTokens, usage.TotalTokens,
		)))

	case "/undo":
		return m.undoLastCheckpoint()

	case "/diff":
		return m.showDiff()

	case "/agent":
		if len(args) > 0 {
			task := strings.Join(args, " ")
			m.appendHistory(styleSystem.Render(fmt.Sprintf("🤖 starting agent: %s", task)))
			return m.runAgent(task)
		}

	case "/exit", "/quit", "/q":
		return tea.Quit

	default:
		m.appendHistory(styleError.Render(fmt.Sprintf("unknown command: %s (type /help)", cmd)))
	}

	m.viewport.SetContent(strings.Join(m.history, "\n"))
	m.viewport.GotoBottom()
	return nil
}

func (m *Model) streamResponse() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithCancel(context.Background())
		m.cancelFn = cancel
		defer cancel()

		ch, err := m.session.Stream(ctx)
		if err != nil {
			return streamDoneMsg{err: err}
		}

			for evt := range ch {
			if evt.Err != nil {
				return streamDoneMsg{err: evt.Err}
			}
			if evt.Done {
				break
			}
		}
		return streamDoneMsg{}
	}
}


func (m *Model) runAgent(task string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()

		sessionID := fmt.Sprintf("agent-%d", os.Getpid())
		_, opts, _ := m.cfg.ActiveProvider()
		agentSession := chat.NewSession(sessionID, m.provider, opts.MaxTokens, opts.Temperature)

		a := agent.New(agentSession, m.toolReg, m.checkMgr,
			func(name, desc string) bool { return true }, // auto-approve in TUI for now
			m.cfg.Agent.MaxIterations,
		)

		go func() {
			_ = a.Run(ctx, task)
		}()

		// Drain events synchronously for MVP
		for evt := range a.Events() {
			_ = evt // events will be displayed via agentEventMsg in full version
		}
		return streamDoneMsg{}
	}
}

func (m *Model) handleAgentEvent(evt agent.Event) tea.Cmd {
	switch evt.Type {
	case agent.EventMessage:
		m.appendHistory(styleAssistant.Render("Agent: ") + evt.Message)
	case agent.EventTool:
		m.appendHistory(styleTool.Render(fmt.Sprintf("  🔧 %s(%s)", evt.Tool, evt.Message)))
	case agent.EventToolDone:
		result := evt.Result
		if len(result) > 200 {
			result = result[:200] + "..."
		}
		m.appendHistory(styleTool.Render(fmt.Sprintf("     ✓ %s", result)))
	case agent.EventDone:
		m.loading = false
		m.appendHistory(styleSystem.Render("✓ agent task complete"))
	case agent.EventError:
		m.loading = false
		m.appendHistory(styleError.Render("✗ agent error: " + evt.Err.Error()))
	}
	m.viewport.SetContent(strings.Join(m.history, "\n"))
	m.viewport.GotoBottom()
	return nil
}

func (m *Model) undoLastCheckpoint() tea.Cmd {
	return func() tea.Msg {
		cp, err := m.checkMgr.Latest()
		if err != nil || cp == nil {
			return errorMsg(fmt.Errorf("no checkpoint to restore"))
		}
		if err := m.checkMgr.Restore(cp.ID); err != nil {
			return errorMsg(err)
		}
		m.appendHistory(styleSystem.Render(fmt.Sprintf("✓ restored checkpoint: %s (%s)", cp.Label, cp.Timestamp.Format("15:04:05"))))
		m.viewport.SetContent(strings.Join(m.history, "\n"))
		m.viewport.GotoBottom()
		return nil
	}
}

func (m *Model) showDiff() tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		diff, err := gitDiff(ctx)
		if err != nil {
			return errorMsg(err)
		}
		if diff == "" {
			diff = "(no changes)"
		}
		m.appendHistory(styleTool.Render("git diff:\n" + diff))
		m.viewport.SetContent(strings.Join(m.history, "\n"))
		m.viewport.GotoBottom()
		return nil
	}
}

func (m *Model) appendHistory(line string) {
	m.history = append(m.history, line)
	m.viewport.SetContent(strings.Join(m.history, "\n"))
	m.viewport.GotoBottom()
}

func (m *Model) appendToLast(delta string) {
	if len(m.history) == 0 {
		m.history = append(m.history, delta)
		return
	}
	m.history[len(m.history)-1] += delta
}

func (m *Model) buildContextualMessage(input string) string {
	if len(m.context) == 0 {
		return input
	}
	var sb strings.Builder
	sb.WriteString(input)
	sb.WriteString("\n\nContext files:\n")
	for _, path := range m.context {
		content, err := os.ReadFile(path)
		if err != nil {
			sb.WriteString(fmt.Sprintf("\n[%s: could not read: %v]\n", path, err))
			continue
		}
		sb.WriteString(fmt.Sprintf("\n--- %s ---\n%s\n", path, string(content)))
	}
	return sb.String()
}

func execCmd(ctx context.Context, name string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, name, args...)
}

func gitDiff(ctx context.Context) (string, error) {
	cmd := execCmd(ctx, "git", "diff", "--stat")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), nil // git diff returns exit 1 if no changes
	}
	return strings.TrimSpace(string(out)), nil
}
