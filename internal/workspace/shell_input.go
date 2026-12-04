package workspace

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
)

var (
	ErrShellInputTarget   = errors.New("目标终端已切换、关闭或退出")
	ErrShellInputCanceled = errors.New("已取消命令输入")
	ErrInvalidCommand     = errors.New("命令必须是非空单行文本，不含控制字符，且不超过 4096 字节")
)

func (w *workspace) ActiveSessionID() (int, error) {
	if w.active == nil || w.active.term == nil {
		return 0, ErrNoActiveShell
	}
	return w.active.id, nil
}

func (w *workspace) inputTarget(id int) (*session, error) {
	s := w.active
	if w.page != "" || s == nil || s.term == nil || s.id != id {
		return nil, ErrShellInputTarget
	}
	if s.exited() {
		return nil, ErrShellInputTarget
	}
	return s, nil
}

// RequestCommandInput asks before pasting into the foreground program. A nil
// result means input was queued, not that a shell accepted or executed it.
func (w *workspace) RequestCommandInput(sessionID int, command string, done func(error)) {
	if done == nil {
		done = func(error) {}
	}
	done(w.confirmCommandInput(sessionID, command, func(s *session) (bool, error) {
		result, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:        w.win,
			Type:          mygo.MessageQuestion,
			Title:         fmt.Sprintf("向 %s（#%d）输入命令？", s.name, s.id),
			Message:       "将粘贴到当前光标处，不会清空已有输入或发送回车。请确认前台程序和命令：",
			Detail:        command,
			Buttons:       []string{"输入命令", "取消"},
			DefaultButton: 1,
			CancelButton:  1,
		})
		return result.Button == 0, err
	}))
}

func (w *workspace) confirmCommandInput(sessionID int, command string, confirm func(*session) (bool, error)) error {
	s, err := w.inputTarget(sessionID)
	if err != nil {
		return err
	}
	if len(command) > 4096 || !utf8.ValidString(command) || strings.TrimSpace(command) == "" || strings.IndexFunc(command, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return ErrInvalidCommand
	}
	accepted, err := confirm(s)
	if err != nil {
		return err
	}
	if !accepted {
		return ErrShellInputCanceled
	}
	// A modal dialog pumps UI events. Recheck the captured tab after consent.
	target, err := w.inputTarget(sessionID)
	if err == nil {
		target.term.Paste(command)
	}
	return err
}
