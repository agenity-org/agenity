package runtime

import "slices"

// The terminal of an agent is the one in the dashboard, also when the daemon was
// started in another one. claude-code draws other marks on a text console, does
// not take Enter in screen, and asks about the terminal's settings in an editor.
const (
	agentTerm      = "TERM=xterm-256color" // 256 colours: with fewer the bars and the mascot are drawn in harsh ones
	agentColorTerm = "COLORTERM=truecolor"
)

// personsTerminal are the variables that name the terminal in which a person
// started the daemon, or its size. claude-code takes nearly the same ones from
// the agents that it starts itself. CI, NO_COLOR, the language and SSH_* stay:
// they change nothing that Agenity reads. GIT_ASKPASS and VSCODE_GIT_* stay too:
// through them an editor gives git its sign-in.
var personsTerminal = []string{
	"TERM_PROGRAM", "TERM_PROGRAM_VERSION", "TERMINAL_EMULATOR", "FORCE_CODE_TERMINAL", "CLAUDE_CODE_SSE_PORT", "__CFBundleIdentifier",
	"TMUX", "TMUX_PANE", "TMUX_PLUGIN_MANAGER_PATH", "STY", "ZELLIJ",
	"ALACRITTY_LOG", "CURSOR_TRACE_ID", "GNOME_TERMINAL_SERVICE", "ITERM_SESSION_ID", "KITTY_WINDOW_ID", "KONSOLE_VERSION", "LC_TERMINAL",
	"TERMINATOR_UUID", "TILIX_ID", "VTE_VERSION", "WT_SESSION", "XTERM_VERSION", "ZED_TERM",
	"COLORFGBG", "COLUMNS", "LINES",
}

// withoutPersonsTerminal returns env without them. What was set for this agent
// stays.
func withoutPersonsTerminal(env []string, set map[string]string) []string {
	return stripEnv(env, slices.DeleteFunc(slices.Clone(personsTerminal), func(name string) bool {
		_, ours := set[name]
		return ours
	})...)
}
