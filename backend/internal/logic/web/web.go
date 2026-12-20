// Package web hands out captures as files.
package web

import (
	"fmt"
	"net/http"
	"strconv"

	"messwerk/internal/logic"
)

// Handler serves files under /media/logic/.
type Handler struct{ Service *logic.Service }

// Mount adds the paths.
func (h Handler) Mount(mux *http.ServeMux) {
	mux.HandleFunc("GET /media/logic/{file}", h.file)
}

// file is <number>.vcd.
func (h Handler) file(w http.ResponseWriter, r *http.Request) {
	var number int
	if _, err := fmt.Sscanf(r.PathValue("file"), "%d.vcd", &number); err != nil || r.PathValue("file") != strconv.Itoa(number)+".vcd" || number < 1 {
		http.NotFound(w, r)
		return
	}
	c, err := h.Service.Capture(number)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="logic %s.vcd"`, c.At.Format("2006-01-02 15-04-05")))
	_ = c.WriteVCD(w) // an error means that nobody is there any more
}
