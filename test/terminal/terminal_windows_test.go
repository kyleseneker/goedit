package terminal

import (
	"errors"
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

type windowsProcess struct {
	in, out *os.File // our ends of what goes to the terminal, and what comes from it
	console windows.Handle
	process windows.Handle
	close   func() error
}

// start runs a program in a new terminal.
func start(dir string, env []string, w, h int, program string, args ...string) (process, error) {
	var itsIn, ourIn, ourOut, itsOut windows.Handle
	if err := errors.Join(windows.CreatePipe(&itsIn, &ourIn, nil, 0), windows.CreatePipe(&ourOut, &itsOut, nil, 0)); err != nil {
		return nil, err
	}
	p := &windowsProcess{in: os.NewFile(uintptr(ourIn), "in"), out: os.NewFile(uintptr(ourOut), "out")}
	err := windows.CreatePseudoConsole(windows.Coord{X: int16(w), Y: int16(h)}, itsIn, itsOut, 0, &p.console)
	if err := errors.Join(err, windows.CloseHandle(itsIn), windows.CloseHandle(itsOut)); err != nil {
		return nil, err
	}
	p.close = sync.OnceValue(func() error {
		windows.ClosePseudoConsole(p.console)
		return errors.Join(p.in.Close(), p.out.Close())
	})
	if err := p.start(dir, env, append([]string{program}, args...)); err != nil {
		return nil, errors.Join(err, p.close())
	}
	return p, nil
}

func (p *windowsProcess) start(dir string, env, command []string) error {
	attributes, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return err
	}
	defer attributes.Delete()
	// It takes the handle itself, where others take a pointer to a value.
	console := *(*unsafe.Pointer)(unsafe.Pointer(&p.console))
	if err := attributes.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, console, unsafe.Sizeof(p.console)); err != nil {
		return err
	}
	info := windows.StartupInfoEx{ProcThreadAttributeList: attributes.List()}
	info.Cb = uint32(unsafe.Sizeof(info))
	info.Flags = windows.STARTF_USESTDHANDLES // none, or it would get those of the tests

	line, err1 := windows.UTF16PtrFromString(windows.ComposeCommandLine(command))
	folder, err2 := windows.UTF16PtrFromString(dir)
	if err := errors.Join(err1, err2); err != nil {
		return err
	}
	var block []uint16
	for _, s := range env {
		v, err := windows.UTF16FromString(s)
		if err != nil {
			return err
		}
		block = append(block, v...)
	}
	block = append(block, 0)
	var made windows.ProcessInformation
	const flags = windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_UNICODE_ENVIRONMENT
	if err := windows.CreateProcess(nil, line, nil, nil, false, flags, &block[0], folder, &info.StartupInfo, &made); err != nil {
		return err
	}
	p.process = made.Process
	return windows.CloseHandle(made.Thread)
}

func (p *windowsProcess) Read(b []byte) (int, error)  { return p.out.Read(b) }
func (p *windowsProcess) Write(b []byte) (int, error) { return p.in.Write(b) }
func (p *windowsProcess) Close() error                { return p.close() }

func (p *windowsProcess) resize(w, h int) error {
	return windows.ResizePseudoConsole(p.console, windows.Coord{X: int16(w), Y: int16(h)})
}

func (p *windowsProcess) kill() error { return windows.TerminateProcess(p.process, 9) }

func (p *windowsProcess) wait() int {
	var code uint32
	_, err := windows.WaitForSingleObject(p.process, windows.INFINITE)
	if err = errors.Join(err, windows.GetExitCodeProcess(p.process, &code)); err != nil {
		return -1
	}
	return int(code)
}
