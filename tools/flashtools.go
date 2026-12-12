package tools

import (
	"io"
	"path/filepath"
	"runtime"
)

// buildDFUUtil builds dfu-util statically against the locked libusb.
// configure accepts USB_CFLAGS/USB_LIBS directly, avoiding pkg-config.
func buildDFUUtil(root string, s Set, archive, sum, prefix string, log io.Writer) error {
	usb, err := ensureSource(root, s, "libusb", log)
	if err != nil {
		return err
	}
	libs := filepath.Join(usb, "lib", "libusb-1.0.a")
	if runtime.GOOS == "darwin" {
		libs += " -framework CoreFoundation -framework IOKit -framework Security -lobjc"
	} else {
		libs += " -lpthread"
	}
	env := append(buildEnv(root, nil), "USB_CFLAGS=-I"+filepath.Join(usb, "include", "libusb-1.0"), "USB_LIBS="+libs)
	return buildFromSourceEnv(root, archive, sum, prefix, env, nil, log)
}
