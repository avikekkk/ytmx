//go:build unix && cgo

package player

/*
#include <mpv/client.h>

int endFileReason(void *data) {
	if (data == NULL) {
		return -1;
	}
	return ((mpv_event_end_file *)data)->reason;
}
*/
import "C"

import "unsafe"

func finalEndFile(data unsafe.Pointer) bool {
	reason := C.endFileReason(data)
	if reason < 0 {
		return false
	}
	return reason != C.MPV_END_FILE_REASON_STOP &&
		reason != C.MPV_END_FILE_REASON_REDIRECT
}
