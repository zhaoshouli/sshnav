package ui

import (
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/lucasb-eyer/go-colorful"
	"github.com/mattn/go-runewidth"
	"github.com/zhaoshouli/sshnav/internal/config"
	"github.com/zhaoshouli/sshnav/internal/history"
	"github.com/zhaoshouli/sshnav/internal/secret"
	"github.com/zhaoshouli/sshnav/internal/sshcmd"
)

type mode int

const (
	modeList mode = iota
	modeSearch
	modeForm
	modeConfirm
	modeSudoAsk // ask before history connect: sudo -i?
	modeHelp    // full keybinding overlay (h)
)

type formKind int

const (
	formAdd formKind = iota
	formEdit
	formTemp // ad-hoc connect, not written to ssh config
)

type rowKind int

const (
	rowConfig rowKind = iota
	rowHistory
)

type listRow struct {
	kind   rowKind
	cfgIx  int
	histIx int
	name   string
	host   string
	user   string
	port   string
	source string
}

type Model struct {
	configPath string
	home       string
	doc        *config.Document
	hist       *history.Store

	rows   []listRow
	cursor int
	mode   mode
	filter string
	status string
	statusID int // increments so stale clear timers don't wipe newer status
	errMsg string
	width  int
	height int
	shimmer int

	formKind   formKind
	formEditIx int // config host index, or history index for formTemp refill
	inputs     []textinput.Model
	focus      int
	formErr    string
	formErrID  int // increments so stale clear timers don't wipe newer form errors
	formFields []formField
	formSudo   bool // temp form: sudo -i after login

	confirmConfig bool // true=delete ssh config host; false=delete history
	confirmIx     int

	sudoAskEntry   history.Entry
	sudoAskChecked bool
}

func New(configPath string) (*Model, error) {
	home, _ := os.UserHomeDir()
	doc, err := config.Load(configPath)
	if err != nil {
		return nil, err
	}
	histPath, err := history.DefaultPath()
	if err != nil {
		return nil, err
	}
	hist, err := history.Load(histPath)
	if err != nil {
		return nil, err
	}
	m := &Model{
		configPath: configPath,
		home:       home,
		doc:        doc,
		hist:       hist,
	}
	m.rebuildRows()
	return m, nil
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, shimmerTick())
}

type shimmerMsg struct{}
type clearStatusMsg struct{ id int }
type clearFormErrMsg struct{ id int }
type clearConnectErrMsg struct{ id int }

func shimmerTick() tea.Cmd {
	// ~55fps — smooth enough for Claude-like light sweep
	return tea.Tick(18*time.Millisecond, func(time.Time) tea.Msg {
		return shimmerMsg{}
	})
}

// setStatus shows a footer tip that auto-clears after 5 seconds.
func (m *Model) setStatus(s string) tea.Cmd {
	m.status = s
	m.errMsg = ""
	m.statusID++
	id := m.statusID
	return tea.Tick(5*time.Second, func(time.Time) tea.Msg {
		return clearStatusMsg{id: id}
	})
}

// setFormErr shows a form validation error that auto-clears after 5 seconds.
func (m *Model) setFormErr(s string) tea.Cmd {
	m.formErr = s
	m.formErrID++
	id := m.formErrID
	return tea.Tick(5*time.Second, func(time.Time) tea.Msg {
		return clearFormErrMsg{id: id}
	})
}

// setConnectErr shows a connection failure tip that auto-clears after 15 seconds.
func (m *Model) setConnectErr(err error, detail string) tea.Cmd {
	m.errMsg = sshcmd.ExplainFailure(detail, err)
	m.status = ""
	m.statusID++
	id := m.statusID
	return tea.Tick(15*time.Second, func(time.Time) tea.Msg {
		return clearConnectErrMsg{id: id}
	})
}

func (m *Model) reload() error {
	doc, err := config.Load(m.configPath)
	if err != nil {
		return err
	}
	m.doc = doc
	hist, err := history.Load(m.hist.Path)
	if err != nil {
		return err
	}
	m.hist = hist
	m.rebuildRows()
	return nil
}

func (m *Model) rebuildRows() {
	q := strings.ToLower(strings.TrimSpace(m.filter))
	m.rows = nil
	for i, h := range m.doc.Hosts {
		if q == "" || hostMatches(h, q) {
			m.rows = append(m.rows, listRow{
				kind:   rowConfig,
				cfgIx:  i,
				name:   h.DisplayName(),
				host:   h.HostName,
				user:   h.User,
				port:   displayPort(h.Port),
				source: h.RelSource(m.home),
			})
		}
	}
	for i, e := range m.hist.Entries {
		if q == "" || historyMatches(e, q) {
			m.rows = append(m.rows, listRow{
				kind:   rowHistory,
				histIx: i,
				name:   e.DisplayName(),
				host:   e.HostName,
				user:   e.User,
				port:   displayPort(e.Port),
				source: historySource(e),
			})
		}
	}
	if m.cursor >= len(m.rows) {
		m.cursor = len(m.rows) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

func hostMatches(h config.Host, q string) bool {
	blob := strings.ToLower(strings.Join([]string{
		h.DisplayName(), h.HostName, h.User, h.Port, h.IdentityFile,
	}, " "))
	return strings.Contains(blob, q)
}

func historyMatches(e history.Entry, q string) bool {
	blob := strings.ToLower(strings.Join([]string{
		e.DisplayName(), e.HostName, e.User, e.Port, e.IdentityFile, "历史", "temp",
	}, " "))
	return strings.Contains(blob, q)
}

func historySource(e history.Entry) string {
	parts := []string{"历史"}
	if e.PasswordEnc != "" {
		parts = append(parts, "密")
	}
	if e.SudoRoot {
		parts = append(parts, "sudo")
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return strings.Join(parts, "/")
}

// displayPort shows OpenSSH default 22 when Port is unset.
func displayPort(port string) string {
	if strings.TrimSpace(port) == "" {
		return "22"
	}
	return strings.TrimSpace(port)
}

type sshDoneMsg struct {
	err        error
	detail     string // captured ssh probe output for actionable tips
	remoteExit int    // remote shell / command exit status when not an ssh failure
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resizeInputs()
		return m, nil
	case shimmerMsg:
		if m.mode == modeList || m.mode == modeSearch {
			m.shimmer++
		}
		return m, shimmerTick()
	case clearStatusMsg:
		if msg.id == m.statusID {
			m.status = ""
		}
		return m, nil
	case clearFormErrMsg:
		if msg.id == m.formErrID {
			m.formErr = ""
		}
		return m, nil
	case clearConnectErrMsg:
		if msg.id == m.statusID {
			m.errMsg = ""
		}
		return m, nil
	case sshDoneMsg:
		m.mode = modeList
		m.errMsg = ""
		_ = m.reload()
		if msg.err != nil {
			return m, m.setConnectErr(msg.err, msg.detail)
		}
		if msg.remoteExit > 0 {
			return m, m.setStatus(fmt.Sprintf("会话已结束（远端退出码 %d）", msg.remoteExit))
		}
		return m, m.setStatus("会话已结束")
	case tea.KeyMsg:
		switch m.mode {
		case modeList:
			return m.updateList(msg)
		case modeSearch:
			return m.updateSearch(msg)
		case modeForm:
			return m.updateForm(msg)
		case modeConfirm:
			return m.updateConfirm(msg)
		case modeSudoAsk:
			return m.updateSudoAsk(msg)
		case modeHelp:
			return m.updateHelp(msg)
		}
	}
	return m, nil
}

func (m *Model) moveCursor(delta int) {
	if len(m.rows) == 0 {
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.rows) {
		m.cursor = len(m.rows) - 1
	}
	m.shimmer = 0
}

func (m *Model) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "up", "k":
		m.moveCursor(-1)
	case "down", "j":
		m.moveCursor(1)
	case "home":
		m.cursor = 0
		m.shimmer = 0
	case "end":
		if len(m.rows) > 0 {
			m.cursor = len(m.rows) - 1
			m.shimmer = 0
		}
	case "/":
		m.mode = modeSearch
		m.errMsg = ""
	case "a":
		m.openForm(formAdd, -1)
	case "t":
		m.openForm(formTemp, -1)
	case "e":
		if len(m.rows) == 0 {
			m.errMsg = "没有可编辑的条目"
			return m, nil
		}
		row := m.rows[m.cursor]
		if row.kind == rowConfig {
			m.openForm(formEdit, row.cfgIx)
		} else {
			m.openForm(formTemp, row.histIx)
		}
	case "d":
		if len(m.rows) == 0 {
			m.errMsg = "没有可删除的条目"
			return m, nil
		}
		row := m.rows[m.cursor]
		m.confirmConfig = row.kind == rowConfig
		if row.kind == rowConfig {
			m.confirmIx = row.cfgIx
		} else {
			m.confirmIx = row.histIx
		}
		m.mode = modeConfirm
		m.errMsg = ""
	case "enter":
		if len(m.rows) == 0 {
			return m, nil
		}
		row := m.rows[m.cursor]
		if row.kind == rowHistory {
			m.openSudoAsk(m.hist.Entries[row.histIx])
			return m, nil
		}
		return m, m.connectRow(row)
	case "r":
		if err := m.reload(); err != nil {
			m.errMsg = err.Error()
		} else {
			m.errMsg = ""
			return m, m.setStatus("已重新加载")
		}
	case "c":
		return m, m.copySSHCommand()
	case "p":
		return m, m.copyPassword()
	case "h":
		m.mode = modeHelp
		m.errMsg = ""
		return m, nil
	}
	return m, nil
}

func (m *Model) updateHelp(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "h", "esc", "q", "enter":
		m.mode = modeList
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

func (m *Model) updateSearch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeList
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	case "enter":
		if len(m.rows) > 0 {
			row := m.rows[m.cursor]
			if row.kind == rowHistory {
				m.openSudoAsk(m.hist.Entries[row.histIx])
				return m, nil
			}
			return m, m.connectRow(row)
		}
	case "up", "ctrl+k":
		m.moveCursor(-1)
	case "down", "ctrl+j":
		m.moveCursor(1)
	case "backspace":
		if len(m.filter) > 0 {
			r := []rune(m.filter)
			m.filter = string(r[:len(r)-1])
			m.rebuildRows()
		}
	default:
		if msg.Type == tea.KeyRunes && len(msg.Runes) > 0 {
			m.filter += string(msg.Runes)
			m.rebuildRows()
		}
	}
	return m, nil
}

func (m *Model) resizeInputs() {
	if len(m.inputs) == 0 {
		return
	}
	w := m.panelWidth() - 24
	if w < 20 {
		w = 20
	}
	for i := range m.inputs {
		m.inputs[i].Width = w
	}
}

func (m *Model) openForm(kind formKind, ix int) {
	m.formKind = kind
	m.formEditIx = ix
	m.formErr = ""
	m.errMsg = ""
	m.formSudo = false

	switch kind {
	case formTemp:
		m.formFields = tempFormFields
	default:
		m.formFields = configFormFields
	}

	m.inputs = make([]textinput.Model, len(m.formFields))
	for i, f := range m.formFields {
		ti := textinput.New()
		ti.Prompt = ""
		ti.PromptStyle = lipgloss.NewStyle()
		ti.Placeholder = f.placeholder
		ti.CharLimit = 256
		if f.echoPassword {
			ti.EchoMode = textinput.EchoPassword
			ti.EchoCharacter = '•'
		}
		m.inputs[i] = ti
	}
	m.resizeInputs()

	switch kind {
	case formEdit:
		if ix >= 0 && ix < len(m.doc.Hosts) {
			h := m.doc.Hosts[ix]
			m.inputs[0].SetValue(h.DisplayName())
			m.inputs[1].SetValue(h.HostName)
			m.inputs[2].SetValue(h.User)
			m.inputs[3].SetValue(h.Port)
			m.inputs[4].SetValue(h.IdentityFile)
		}
	case formTemp:
		if ix >= 0 && ix < len(m.hist.Entries) {
			e := m.hist.Entries[ix]
			m.inputs[0].SetValue(e.Label)
			m.inputs[1].SetValue(e.HostName)
			m.inputs[2].SetValue(e.User)
			m.inputs[3].SetValue(e.Port)
			m.inputs[4].SetValue(e.IdentityFile)
			if e.PasswordEnc != "" {
				m.inputs[5].Placeholder = "已加密保存（留空则保持原密码）"
			}
			m.formSudo = e.SudoRoot
		}
	}

	m.focus = 0
	if kind == formTemp {
		m.focus = 1 // HostName first when label empty
	}
	m.inputs[m.focus].Focus()
	m.mode = modeForm
}

func (m *Model) formItemCount() int {
	n := len(m.inputs)
	if m.formKind == formTemp {
		n++ // virtual sudo checkbox
	}
	return n
}

func (m *Model) focusFormItem(idx int) {
	for i := range m.inputs {
		m.inputs[i].Blur()
	}
	m.focus = idx
	if idx < len(m.inputs) {
		m.inputs[idx].Focus()
	}
}

func (m *Model) updateForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	n := m.formItemCount()
	switch msg.String() {
	case "esc":
		m.mode = modeList
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	case "tab", "down":
		m.focusFormItem((m.focus + 1) % n)
		return m, nil
	case "shift+tab", "up":
		m.focusFormItem((m.focus - 1 + n) % n)
		return m, nil
	case " ":
		if m.formKind == formTemp && m.focus == len(m.inputs) {
			m.formSudo = !m.formSudo
			return m, nil
		}
	case "enter":
		return m.submitForm()
	}
	if m.focus < len(m.inputs) {
		var cmd tea.Cmd
		m.inputs[m.focus], cmd = m.inputs[m.focus].Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *Model) submitForm() (tea.Model, tea.Cmd) {
	if m.formKind == formTemp {
		e := history.Entry{
			Label:        strings.TrimSpace(m.inputs[0].Value()),
			HostName:     strings.TrimSpace(m.inputs[1].Value()),
			User:         strings.TrimSpace(m.inputs[2].Value()),
			Port:         strings.TrimSpace(m.inputs[3].Value()),
			IdentityFile: strings.TrimSpace(m.inputs[4].Value()),
			SudoRoot:     m.formSudo,
		}
		if msg := e.Validate(); msg != "" {
			return m, m.setFormErr(msg)
		}
		plainPass := m.inputs[5].Value()
		if plainPass != "" {
			key, err := secret.LoadOrCreateKey()
			if err != nil {
				return m, m.setFormErr("密钥初始化失败: " + err.Error())
			}
			enc, err := secret.Encrypt(key, plainPass)
			if err != nil {
				return m, m.setFormErr("密码加密失败: " + err.Error())
			}
			e.PasswordEnc = enc
		}
		if m.formSudo {
			// Need a password now or already stored.
			hasStored := false
			if m.formEditIx >= 0 && m.formEditIx < len(m.hist.Entries) {
				hasStored = m.hist.Entries[m.formEditIx].PasswordEnc != ""
			}
			if plainPass == "" && !hasStored && e.PasswordEnc == "" {
				return m, m.setFormErr("sudo -i 需要密码，请填写 Password")
			}
		}
		editing := m.formEditIx >= 0 && m.formEditIx < len(m.hist.Entries)
		var err error
		if editing {
			err = m.hist.ReplaceAt(m.formEditIx, e)
		} else {
			err = m.hist.Touch(e)
		}
		if err != nil {
			return m, m.setFormErr(err.Error())
		}
		_ = m.reload()
		var saved history.Entry
		for _, item := range m.hist.Entries {
			if item.Key() == e.Key() {
				saved = item
				break
			}
		}
		saved.SudoRoot = m.formSudo
		m.mode = modeList
		m.errMsg = ""
		status := "已更新 " + saved.DisplayName()
		if !editing {
			status = "临时连接 " + saved.DisplayName()
		}
		return m, tea.Batch(
			m.setStatus(status),
			m.connectHistory(saved),
		)
	}

	rawHost := strings.TrimSpace(m.inputs[0].Value())
	if rawHost == "" {
		return m, m.setFormErr("Host 别名不能为空")
	}
	for _, r := range rawHost {
		if r > 127 {
			return m, m.setFormErr("Host 别名不能包含中文或非 ASCII 字符")
		}
	}
	h := config.Host{
		Aliases:      config.ParseAliases(rawHost),
		HostName:     strings.TrimSpace(m.inputs[1].Value()),
		User:         strings.TrimSpace(m.inputs[2].Value()),
		Port:         strings.TrimSpace(m.inputs[3].Value()),
		IdentityFile: strings.TrimSpace(m.inputs[4].Value()),
	}
	selfIx := -1
	if m.formKind == formEdit {
		selfIx = m.formEditIx
	}
	if msg := h.Validate(m.doc.Hosts, selfIx); msg != "" {
		return m, m.setFormErr(msg)
	}
	var err error
	if m.formKind == formAdd {
		err = m.doc.AddHost(h)
	} else {
		err = m.doc.UpdateHost(m.formEditIx, h)
	}
	if err != nil {
		return m, m.setFormErr(err.Error())
	}
	if err := m.reload(); err != nil {
		m.errMsg = err.Error()
		m.mode = modeList
		return m, nil
	}
	msg := "已更新 " + h.DisplayName()
	if m.formKind == formAdd {
		msg = "已新增 " + h.DisplayName()
	}
	m.mode = modeList
	return m, m.setStatus(msg)
}

func (m *Model) openSudoAsk(e history.Entry) {
	m.sudoAskEntry = e
	m.sudoAskChecked = e.SudoRoot
	m.errMsg = ""
	m.mode = modeSudoAsk
}

func (m *Model) updateSudoAsk(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeList
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	case " ", "tab":
		m.sudoAskChecked = !m.sudoAskChecked
		return m, nil
	case "y", "Y":
		m.sudoAskChecked = true
		return m, nil
	case "n", "N":
		m.sudoAskChecked = false
		return m, nil
	case "enter":
		e := m.sudoAskEntry
		e.SudoRoot = m.sudoAskChecked
		if e.SudoRoot && e.PasswordEnc == "" {
			m.errMsg = "已勾选 sudo -i，但该历史没有保存密码，请先编辑并填写密码"
			m.mode = modeList
			return m, nil
		}
		_ = m.hist.Touch(e)
		_ = m.reload()
		// reload may reorder; find by key
		for _, item := range m.hist.Entries {
			if item.Key() == e.Key() {
				e = item
				e.SudoRoot = m.sudoAskChecked
				break
			}
		}
		m.mode = modeList
		return m, m.connectHistory(e)
	}
	return m, nil
}

func (m *Model) updateConfirm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y":
		if m.confirmConfig {
			h := m.doc.Hosts[m.confirmIx]
			name := h.DisplayName()
			if err := m.doc.DeleteHost(m.confirmIx); err != nil {
				m.errMsg = err.Error()
				m.mode = modeList
				return m, nil
			}
			if err := m.reload(); err != nil {
				m.errMsg = err.Error()
				m.mode = modeList
				return m, nil
			}
			m.mode = modeList
			return m, m.setStatus("已删除配置 " + name)
		}
		name := m.hist.Entries[m.confirmIx].DisplayName()
		if err := m.hist.Delete(m.confirmIx); err != nil {
			m.errMsg = err.Error()
			m.mode = modeList
			return m, nil
		}
		m.rebuildRows()
		m.mode = modeList
		return m, m.setStatus("已删除历史 " + name)
	case "n", "N", "esc":
		m.mode = modeList
	}
	return m, nil
}

func (m *Model) copySSHCommand() tea.Cmd {
	if len(m.rows) == 0 {
		return m.setStatus("没有可复制的条目")
	}
	row := m.rows[m.cursor]
	var cmd string
	if row.kind == rowConfig {
		h := m.doc.Hosts[row.cfgIx]
		cmd = sshcmd.AliasShell(h.ConnectAlias())
	} else {
		e := m.hist.Entries[row.histIx]
		cmd = sshcmd.ShellCommand(sshcmd.Options{
			HostName:     e.HostName,
			User:         e.User,
			Port:         e.Port,
			IdentityFile: e.IdentityFile,
		})
	}
	if err := clipboard.WriteAll(cmd); err != nil {
		m.errMsg = "复制命令失败: " + err.Error()
		return nil
	}
	return m.setStatus("已复制命令: " + truncate(cmd, 48))
}

func (m *Model) copyPassword() tea.Cmd {
	if len(m.rows) == 0 {
		return m.setStatus("没有可复制的条目")
	}
	row := m.rows[m.cursor]
	if row.kind == rowConfig {
		return m.setStatus("配置主机未保存密码，可用 c 复制 ssh 命令")
	}
	e := m.hist.Entries[row.histIx]
	if strings.TrimSpace(e.PasswordEnc) == "" {
		return m.setStatus("该条目没有保存密码")
	}
	key, err := secret.LoadOrCreateKey()
	if err != nil {
		m.errMsg = "读取密钥失败: " + err.Error()
		return nil
	}
	plain, err := secret.Decrypt(key, e.PasswordEnc)
	if err != nil {
		m.errMsg = "密码解密失败: " + err.Error()
		return nil
	}
	if plain == "" {
		return m.setStatus("该条目没有保存密码")
	}
	if err := clipboard.WriteAll(plain); err != nil {
		m.errMsg = "复制密码失败: " + err.Error()
		return nil
	}
	return m.setStatus("已复制密码（请尽快粘贴，注意剪贴板安全）")
}

func (m *Model) connectRow(row listRow) tea.Cmd {
	h := m.doc.Hosts[row.cfgIx]
	alias := h.ConnectAlias()
	c := sshcmd.ConfigAlias(alias)
	return tea.ExecProcess(c, func(err error) tea.Msg {
		if !sshcmd.IsConnectionError(err) {
			return sshDoneMsg{remoteExit: sshcmd.ExitCode(err)}
		}
		// Interactive ssh only returns exit status; probe again for a readable tip.
		return sshDoneMsg{err: err, detail: sshcmd.DiagnoseAlias(alias)}
	})
}

func (m *Model) connectHistory(e history.Entry) tea.Cmd {
	plain := ""
	if e.PasswordEnc != "" {
		key, err := secret.LoadOrCreateKey()
		if err != nil {
			return func() tea.Msg { return sshDoneMsg{err: fmt.Errorf("读取密钥失败: %w", err)} }
		}
		plain, err = secret.Decrypt(key, e.PasswordEnc)
		if err != nil {
			return func() tea.Msg { return sshDoneMsg{err: fmt.Errorf("密码解密失败: %w", err)} }
		}
	}
	if e.SudoRoot && strings.TrimSpace(plain) == "" {
		return func() tea.Msg {
			return sshDoneMsg{err: fmt.Errorf("sudo -i 需要密码")}
		}
	}
	opt := sshcmd.Options{
		HostName:     e.HostName,
		User:         e.User,
		Port:         e.Port,
		IdentityFile: e.IdentityFile,
		Password:     plain,
		SudoRoot:     e.SudoRoot,
	}
	sess := sshcmd.Connect(opt)
	return tea.ExecProcess(sess.Cmd, func(err error) tea.Msg {
		if !sshcmd.IsConnectionError(err) {
			if sess.Cleanup != nil {
				sess.Cleanup()
			}
			return sshDoneMsg{remoteExit: sshcmd.ExitCode(err)}
		}
		detail := sshcmd.Diagnose(opt)
		if sess.Cleanup != nil {
			sess.Cleanup()
		}
		return sshDoneMsg{err: err, detail: detail}
	})
}

type formField struct {
	name         string
	required     bool
	placeholder  string
	echoPassword bool
}

var configFormFields = []formField{
	{name: "Host", required: true, placeholder: "别名，例如 myserver"},
	{name: "HostName", required: true, placeholder: "IP 或域名"},
	{name: "User", required: false, placeholder: "可选，默认用当前用户"},
	{name: "Port", required: false, placeholder: "可选，默认 22"},
	{name: "IdentityFile", required: false, placeholder: "可选，留空则自动选密钥"},
}

var tempFormFields = []formField{
	{name: "Label", required: false, placeholder: "可选备注名，仅用于历史列表"},
	{name: "HostName", required: true, placeholder: "IP 或域名"},
	{name: "User", required: false, placeholder: "可选，默认用当前用户"},
	{name: "Port", required: false, placeholder: "可选，默认 22"},
	{name: "IdentityFile", required: false, placeholder: "可选；有密码时可留空"},
	{name: "Password", required: false, placeholder: "可选；输入时隐藏，本地加密存储", echoPassword: true},
}

var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	helpStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	errStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	okStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	headerStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Bold(true)
	reqStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	sectionStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("117")).Bold(true)
	selStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("230")).Background(lipgloss.Color("63"))
	dotOnStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("117")).Bold(true)
	dotOffStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	dotLabelOn   = lipgloss.NewStyle().Foreground(lipgloss.Color("189"))
	dotLabelOff  = lipgloss.NewStyle().Foreground(lipgloss.Color("246"))
	dotFocusWrap = lipgloss.NewStyle().Foreground(lipgloss.Color("230")).Background(lipgloss.Color("60")).Padding(0, 1)

	// Claude Code–style selection shimmer (soft lavender + traveling highlight).
	shimmerFgDim = mustColor("#B8A9F5")
	shimmerFgHot = mustColor("#FFFFFF")
	shimmerBgDim = mustColor("#3B2A7A")
	shimmerBgHot = mustColor("#6D4AD8")

	// Gemini-like brand gradient: blue → violet → magenta → pink.
	brandStops = []colorful.Color{
		mustColor("#4C8BF5"),
		mustColor("#7B6CF6"),
		mustColor("#C084FC"),
		mustColor("#F472B6"),
	}
)

func mustColor(hex string) colorful.Color {
	c, err := colorful.Hex(hex)
	if err != nil {
		return colorful.Color{R: 1, G: 1, B: 1}
	}
	return c
}

// brandBanner is the compact 2-line block wordmark for "sshnav".
var brandBanner = []string{
	"█▀▀ █▀▀ █░█ █▄░█ ▄▀█ █░█",
	"▄██ ▄██ █▀█ █░▀█ █▀█ ▀▄▀",
}

// renderBrandName draws a large, readable Gemini-style gradient wordmark.
func renderBrandName() string {
	width := 0
	for _, line := range brandBanner {
		if w := runewidth.StringWidth(line); w > width {
			width = w
		}
	}
	if width < 1 {
		width = 1
	}
	lines := make([]string, len(brandBanner))
	for li, line := range brandBanner {
		var b strings.Builder
		col := 0
		for _, r := range line {
			w := runewidth.RuneWidth(r)
			if w < 1 {
				w = 1
			}
			t := (float64(col) + float64(w)/2) / float64(width)
			c := brandColorAt(t)
			b.WriteString(lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color(c.Hex())).
				Render(string(r)))
			col += w
		}
		lines[li] = b.String()
	}
	return strings.Join(lines, "\n")
}

func brandColorAt(t float64) colorful.Color {
	if t <= 0 {
		return brandStops[0]
	}
	if t >= 1 {
		return brandStops[len(brandStops)-1]
	}
	scaled := t * float64(len(brandStops)-1)
	i := int(scaled)
	if i >= len(brandStops)-1 {
		return brandStops[len(brandStops)-1]
	}
	frac := scaled - float64(i)
	return brandStops[i].BlendRgb(brandStops[i+1], frac)
}

// renderShimmer draws a soft gaussian light sweep across the selected row,
// similar to Claude Code's /model picker highlight.
func renderShimmer(text string, frame int) string {
	runes := []rune(text)
	if len(runes) == 0 {
		return ""
	}

	type cell struct {
		r   rune
		mid float64 // visual column center
	}
	cells := make([]cell, 0, len(runes))
	col := 0.0
	for _, r := range runes {
		w := float64(runewidth.RuneWidth(r))
		if w < 1 {
			w = 1
		}
		cells = append(cells, cell{r: r, mid: col + w/2})
		col += w
	}
	totalW := col
	if totalW < 1 {
		totalW = 1
	}

	// Light enters from the left, exits right, then loops — soft & continuous.
	const (
		pad      = 16.0 // off-screen travel so the highlight fully clears
		speed    = 1.15 // columns per frame
		sigma    = 3.4  // gaussian width (larger = softer Claude-like glow)
		trailSig = 7.0  // faint secondary trail
	)
	period := totalW + pad*2
	head := math.Mod(float64(frame)*speed, period) - pad
	trail := head - 5.5

	twoSig := 2 * sigma * sigma
	twoTrail := 2 * trailSig * trailSig

	var b strings.Builder
	b.Grow(len(text) * 28)
	for _, c := range cells {
		d := c.mid - head
		peak := math.Exp(-(d * d) / twoSig)
		td := c.mid - trail
		glow := math.Exp(-(td * td) / twoTrail) * 0.28
		intensity := peak + glow
		if intensity > 1 {
			intensity = 1
		}

		fg := shimmerFgDim.BlendRgb(shimmerFgHot, easeOutQuad(intensity))
		bg := shimmerBgDim.BlendRgb(shimmerBgHot, intensity*0.72)

		st := lipgloss.NewStyle().
			Foreground(lipgloss.Color(fg.Hex())).
			Background(lipgloss.Color(bg.Hex()))
		if intensity > 0.42 {
			st = st.Bold(true)
		}
		b.WriteString(st.Render(string(c.r)))
	}
	return b.String()
}

func easeOutQuad(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return 1 - (1-t)*(1-t)
}

func joinCols(hostW, nameW, userW, portW, srcW int, name, host, user, port, src string) string {
	return strings.Join([]string{
		fitWidth(name, hostW),
		fitWidth(host, nameW),
		fitWidth(user, userW),
		fitWidth(port, portW),
		fitWidth(src, srcW),
	}, " ")
}

// fitWidth truncates/pads by terminal cell width (CJK-aware).
func fitWidth(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if runewidth.StringWidth(s) > width {
		return runewidth.Truncate(s, width, "…")
	}
	return runewidth.FillRight(s, width)
}

func truncate(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if runewidth.StringWidth(s) <= n {
		return s
	}
	return runewidth.Truncate(s, n, "…")
}

func (m *Model) View() string {
	var body string
	switch m.mode {
	case modeForm:
		body = m.viewForm()
	case modeConfirm:
		body = m.viewConfirm()
	case modeSudoAsk:
		body = m.viewSudoAsk()
	case modeHelp:
		body = m.viewHelp()
	default:
		body = m.viewList()
	}
	return m.placeCenter(body)
}

func (m *Model) placeCenter(content string) string {
	w, h := m.width, m.height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Top, content)
}

func panelStyle(width, minHeight int) lipgloss.Style {
	if width < 40 {
		width = 40
	}
	s := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderTop(true).
		BorderBottom(true).
		BorderLeft(false).
		BorderRight(false).
		BorderForeground(lipgloss.Color("238")).
		Padding(1, 3).
		Width(width)
	if minHeight > 0 {
		s = s.Height(minHeight)
	}
	return s
}

func (m *Model) panelWidth() int {
	if m.width <= 0 {
		return 100
	}
	w := m.width - 4
	if w < 48 {
		w = m.width
		if w < 40 {
			w = 40
		}
	}
	return w
}

func (m *Model) panelMinHeight() int {
	if m.height <= 0 {
		return 0
	}
	h := m.height - 3
	if h < 10 {
		h = m.height
	}
	return h
}

func (m *Model) viewList() string {
	pw := m.panelWidth()
	ph := m.panelMinHeight()
	innerW := pw - 6
	if innerW < 40 {
		innerW = pw - 2
	}

	var b strings.Builder
	brand := renderBrandName()
	metaW := innerW - runewidth.StringWidth(brandBanner[1]) - 4
	if metaW < 16 {
		metaW = 16
	}
	meta := helpStyle.Render("SSH Navigator\n" + truncate(m.configPath, metaW))
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Bottom, brand, "  ", meta))
	b.WriteString("\n")
	b.WriteString(helpStyle.Render(strings.Repeat("─", innerW)))
	b.WriteString("\n")

	if m.mode == modeSearch {
		b.WriteString("搜索: " + m.filter + "█\n")
	} else if m.filter != "" {
		b.WriteString(helpStyle.Render("过滤: "+m.filter) + "\n")
	}

	hostW, nameW, userW, portW := 16, 20, 10, 5
	switch {
	case innerW >= 120:
		hostW, nameW, userW, portW = 28, 36, 14, 6
	case innerW >= 100:
		hostW, nameW, userW, portW = 24, 32, 12, 6
	case innerW >= 80:
		hostW, nameW, userW, portW = 20, 26, 12, 5
	}
	const gaps = 4 // spaces between 5 columns
	srcW := innerW - hostW - nameW - userW - portW - gaps
	if srcW < 8 {
		need := 8 - srcW
		nameW -= need
		if nameW < 12 {
			nameW = 12
		}
		srcW = innerW - hostW - nameW - userW - portW - gaps
		if srcW < 6 {
			srcW = 6
		}
	}
	rowWidth := hostW + nameW + userW + portW + srcW + gaps
	if rowWidth > innerW {
		rowWidth = innerW
	}

	header := joinCols(hostW, nameW, userW, portW, srcW, "Name", "HostName", "User", "Port", "Source")
	b.WriteString(headerStyle.Render(fitWidth(header, rowWidth)))
	b.WriteString("\n\n")

	if len(m.rows) == 0 {
		b.WriteString(helpStyle.Render("（无条目 · a 新增配置 · t 临时连接）") + "\n")
	} else {
		lastKind := rowKind(-1)
		for i, row := range m.rows {
			if row.kind != lastKind {
				if row.kind == rowConfig {
					b.WriteString(sectionStyle.Render("配置主机") + "\n")
				} else {
					if lastKind == rowConfig {
						b.WriteString("\n")
					}
					b.WriteString(sectionStyle.Render("历史连接（临时）") + "\n")
				}
				lastKind = row.kind
			}
			line := joinCols(hostW, nameW, userW, portW, srcW,
				row.name, row.host, row.user, row.port, row.source)
			line = fitWidth(line, rowWidth)
			if i == m.cursor {
				b.WriteString(renderShimmer(line, m.shimmer))
			} else {
				b.WriteString(line)
			}
			b.WriteString("\n")
		}
	}

	body := b.String()
	used := lipgloss.Height(body)
	footer := helpStyle.Render(m.listFooterHints())
	if m.errMsg != "" {
		footer += "\n" + errStyle.Render(m.errMsg)
	} else if m.status != "" {
		footer += "\n" + okStyle.Render(m.status)
	}

	contentH := ph - 2
	if contentH < 1 {
		contentH = used + 3
	}
	gap := contentH - used - lipgloss.Height(footer) - 1
	if gap < 1 {
		gap = 1
	}
	body = body + strings.Repeat("\n", gap) + footer
	return panelStyle(pw, ph).Render(body)
}

// listFooterHints returns a short, contextual footer (empty → create first; selected → connect/copy).
func (m *Model) listFooterHints() string {
	if m.mode == modeSearch {
		if len(m.rows) == 0 {
			return "无匹配 · 继续输入或 Esc 返回 · t 临时连接 · a 新增配置"
		}
		return "输入过滤 · ↑↓ 选择 · Enter 连接 · Esc 返回"
	}
	if len(m.rows) == 0 {
		if strings.TrimSpace(m.filter) != "" {
			return "无匹配结果 · / 改搜索 · t 临时连接 · a 新增配置 · h 帮助"
		}
		return "t 临时连接 · a 新增配置 · h 帮助"
	}
	row := m.rows[m.cursor]
	if row.kind == rowHistory {
		return "↑↓ 选择 · Enter 连接 · c 复制命令 · p 复制密码 · e 编辑 · h 帮助"
	}
	return "↑↓ 选择 · Enter 连接 · c 复制命令 · e 编辑 · d 删除 · h 帮助"
}

func (m *Model) viewHelp() string {
	pw := m.panelWidth()
	if pw > 88 {
		pw = 88
	}
	ph := m.panelMinHeight()

	type binding struct {
		key, desc string
	}
	sections := []struct {
		title string
		items []binding
	}{
		{"导航", []binding{
			{"↑ / ↓ 或 k / j", "上下选择"},
			{"Home / End", "跳到首行 / 末行"},
			{"/", "搜索过滤"},
			{"Esc", "退出搜索"},
		}},
		{"连接", []binding{
			{"Enter", "连接选中主机"},
			{"t", "新建临时连接（不写 ssh config）"},
			{"c", "复制 SSH 命令到剪贴板"},
			{"p", "复制已保存密码到剪贴板"},
		}},
		{"编辑", []binding{
			{"a", "新增配置主机"},
			{"e", "编辑当前条目"},
			{"d", "删除当前条目"},
			{"r", "重新加载配置与历史"},
		}},
		{"其它", []binding{
			{"h", "打开 / 关闭本帮助"},
			{"q", "退出 sshnav"},
		}},
	}

	keyStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("117")).Bold(true).Width(18)
	descStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("252"))

	var b strings.Builder
	b.WriteString(titleStyle.Render("快捷键"))
	b.WriteString("\n")
	b.WriteString(helpStyle.Render(strings.Repeat("─", pw-8)))
	b.WriteString("\n")
	b.WriteString(helpStyle.Render("底部只放常用键，完整说明按 h 查看"))
	b.WriteString("\n")

	for _, sec := range sections {
		b.WriteString("\n")
		b.WriteString(sectionStyle.Render(sec.title))
		b.WriteString("\n")
		for _, item := range sec.items {
			b.WriteString("  ")
			b.WriteString(keyStyle.Render(item.key))
			b.WriteString(descStyle.Render(item.desc))
			b.WriteString("\n")
		}
	}

	b.WriteString("\n")
	b.WriteString(helpStyle.Render("按 h / Esc / q 返回列表"))

	body := b.String()
	used := lipgloss.Height(body)
	contentH := ph - 2
	if contentH < 1 {
		contentH = used
	}
	if gap := contentH - used; gap > 0 {
		body += strings.Repeat("\n", gap)
	}
	return panelStyle(pw, ph).Render(body)
}

func (m *Model) viewForm() string {
	title := "新增配置 Host"
	hint := "写入 ~/.ssh/config · * 必填 · 未标可选"
	footer := "Tab 切换 · Enter 保存 · Esc 取消"
	switch m.formKind {
	case formEdit:
		title = "编辑配置 Host"
	case formTemp:
		title = "临时连接"
		hint = "不写入 ssh config · 密码加密存储 · 勾选 sudo 需填写密码"
		footer = "Tab 切换 · Space 切换圆点 · Enter 连接 · Esc 取消"
	}

	pw := m.panelWidth()
	if pw > 90 {
		pw = 90
	}
	if pw < 56 {
		pw = m.panelWidth()
	}

	var b strings.Builder
	b.WriteString(titleStyle.Render(title))
	b.WriteString("\n")
	b.WriteString(helpStyle.Render(strings.Repeat("─", pw-8)))
	b.WriteString("\n")
	b.WriteString(helpStyle.Render(hint))
	b.WriteString("\n\n")

	markStyle := lipgloss.NewStyle().Width(2)
	nameStyle := lipgloss.NewStyle().Width(14)
	fields := m.formFields
	if len(fields) == 0 {
		fields = configFormFields
	}

	for i, ti := range m.inputs {
		f := fields[i]
		mark := " "
		if f.required {
			mark = reqStyle.Render("*")
		}
		row := lipgloss.JoinHorizontal(
			lipgloss.Top,
			markStyle.Render(mark),
			nameStyle.Render(f.name),
			ti.View(),
		)
		b.WriteString(row)
		b.WriteString("\n")
	}
	if m.formKind == formTemp {
		b.WriteString("\n")
		b.WriteString(helpStyle.Render("  提权选项"))
		b.WriteString("\n")
		line := renderDotOption(m.formSudo, "登录后自动 sudo -i 到 root", m.focus == len(m.inputs))
		b.WriteString(line)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	if m.formErr != "" {
		b.WriteString(errStyle.Render("✗ " + m.formErr))
		b.WriteString("\n\n")
	}
	b.WriteString(helpStyle.Render(footer))
	return panelStyle(pw, 0).Render(b.String())
}

func renderDotOption(on bool, label string, focused bool) string {
	dot := "○"
	if on {
		dot = "●"
	}
	// Style plain text once — nested ANSI (style then wrap) can hide glyphs in some terminals.
	plain := fmt.Sprintf("%s  %s", dot, label)
	if focused {
		if on {
			return "  " + lipgloss.NewStyle().
				Foreground(lipgloss.Color("230")).
				Background(lipgloss.Color("63")).
				Bold(true).
				Padding(0, 1).
				Render(plain)
		}
		return "  " + lipgloss.NewStyle().
			Foreground(lipgloss.Color("252")).
			Background(lipgloss.Color("236")).
			Padding(0, 1).
			Render(plain)
	}
	if on {
		return "  " + dotOnStyle.Render(dot) + "  " + dotLabelOn.Render(label)
	}
	return "  " + dotOffStyle.Render(dot) + "  " + dotLabelOff.Render(label)
}

func (m *Model) viewSudoAsk() string {
	pw := m.panelWidth()
	if pw > 64 {
		pw = 64
	}
	e := m.sudoAskEntry
	var b strings.Builder
	b.WriteString(titleStyle.Render("连接前确认"))
	b.WriteString("\n")
	b.WriteString(helpStyle.Render(strings.Repeat("─", pw-8)))
	b.WriteString("\n\n")
	b.WriteString(fmt.Sprintf("目标   %s\n", e.DisplayName()))
	b.WriteString(fmt.Sprintf("主机   %s\n", e.HostName))
	if e.User != "" {
		b.WriteString(fmt.Sprintf("用户   %s\n", e.User))
	}
	b.WriteString("\n")
	b.WriteString(helpStyle.Render("  提权选项"))
	b.WriteString("\n")
	b.WriteString(renderDotOption(m.sudoAskChecked, "登录后自动 sudo -i 到 root", true))
	b.WriteString("\n\n")
	if m.sudoAskChecked && e.PasswordEnc == "" {
		b.WriteString(errStyle.Render("需要已保存的密码才能自动 sudo") + "\n\n")
	} else if m.sudoAskChecked {
		b.WriteString(helpStyle.Render("将使用已保存密码自动完成提权") + "\n\n")
	} else {
		b.WriteString(helpStyle.Render("保持普通用户会话") + "\n\n")
	}
	b.WriteString(helpStyle.Render("Space 切换 · Enter 连接 · Esc 取消"))
	return panelStyle(pw, 0).Render(b.String())
}

func (m *Model) viewConfirm() string {
	pw := m.panelWidth()
	if pw > 72 {
		pw = 72
	}

	var b strings.Builder
	if m.confirmConfig {
		h := m.doc.Hosts[m.confirmIx]
		b.WriteString(titleStyle.Render("确认删除配置"))
		b.WriteString("\n")
		b.WriteString(helpStyle.Render(strings.Repeat("─", pw-8)))
		b.WriteString("\n\n")
		b.WriteString(fmt.Sprintf("Host   %s\n", h.DisplayName()))
		b.WriteString(helpStyle.Render(fmt.Sprintf("文件   %s", truncate(h.SourceFile, pw-12))))
		b.WriteString("\n\n")
		b.WriteString("删除前会写入时间戳备份。\n")
	} else {
		e := m.hist.Entries[m.confirmIx]
		b.WriteString(titleStyle.Render("确认删除历史"))
		b.WriteString("\n")
		b.WriteString(helpStyle.Render(strings.Repeat("─", pw-8)))
		b.WriteString("\n\n")
		b.WriteString(fmt.Sprintf("Name   %s\n", e.DisplayName()))
		b.WriteString(fmt.Sprintf("Host   %s\n", e.HostName))
		b.WriteString("\n")
		b.WriteString("仅从历史记录移除，不影响 ssh config。\n")
	}
	b.WriteString(helpStyle.Render("确认？ [y] 删除  ·  [n]/Esc 取消"))
	return panelStyle(pw, 0).Render(b.String())
}

