//go:build linux && cgo && !wayland && !drm && !android

package main

/*
#cgo linux LDFLAGS: -ldl
#cgo x11 CFLAGS: -DDF_EXPLICIT_X11
#include <dlfcn.h>
#include <stdlib.h>
#include <string.h>

// Use the runtime X11 library already needed by the X11 backend. No extra
// headers, link-time X11 dependency, or Wayland input monitoring. Opening a
// short-lived display keeps the query restricted to focus rearm.
static int focus_keys_down(void) {
#ifndef DF_EXPLICIT_X11
    const char *wayland = getenv("WAYLAND_DISPLAY");
    const char *session = getenv("XDG_SESSION_TYPE");
    if ((wayland && *wayland) || (session && !strcmp(session, "wayland"))) return -1;
#endif
    const char *display = getenv("DISPLAY");
    if (!display || !*display) return -1;
    void *lib = dlopen("libX11.so.6", RTLD_LAZY | RTLD_LOCAL);
    if (!lib) return -1;
    typedef void *(*Open)(const char *);
    typedef int (*Query)(void *, char *);
    typedef int (*Close)(void *);
    Open open = (Open)dlsym(lib, "XOpenDisplay");
    Query query = (Query)dlsym(lib, "XQueryKeymap");
    Close close = (Close)dlsym(lib, "XCloseDisplay");
    int result = -1;
    if (open && query && close) {
        void *d = open(display);
        if (d) {
            char keys[32] = {0};
            // Return only whether anything is physically held, not which key.
            if (query(d, keys)) {
                result = 0;
                for (int i = 0; i < 32; ++i) {
                    if (keys[i]) { result = 1; break; }
                }
            }
            close(d);
        }
    }
    dlclose(lib);
    return result;
}
*/
import "C"

func physicalControlsHeld() (bool, bool) {
	v := C.focus_keys_down()
	return v > 0, v >= 0
}
