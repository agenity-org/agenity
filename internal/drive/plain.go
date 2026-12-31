package drive

import "golang.org/x/sys/unix"

// Plain makes a terminal carry each byte as it is, both ways, and shows nothing of what comes in.
// back undoes that. What is no terminal stays as it is.
func Plain(fd int) (back func()) {
	was, err := unix.IoctlGetTermios(fd, readTerm)
	if err != nil {
		return func() {}
	}
	now := *was
	now.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON
	now.Oflag &^= unix.OPOST
	now.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
	now.Cflag &^= unix.CSIZE | unix.PARENB
	now.Cflag |= unix.CS8
	now.Cc[unix.VMIN], now.Cc[unix.VTIME] = 1, 0
	if unix.IoctlSetTermios(fd, setTerm, &now) != nil {
		return func() {}
	}
	return func() { _ = unix.IoctlSetTermios(fd, setTerm, was) }
}
