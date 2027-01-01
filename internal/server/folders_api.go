package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"castrarium/internal/auth"
	"castrarium/internal/dockerctl"
	"castrarium/internal/store"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Root folders (where the library lives) and External Folders (host folders mapped into the container at
// /data/<name>). Ported from Castrarium V1. Everything here needs ManageSettings.

// rootFolderInUse reports whether library items still live under the root folder at path. The library code
// sets it once it has tables to look in; until then no folder is in use.
var rootFolderInUse = func(ctx context.Context, path string) (bool, error) { return false, nil }

type foldersAPI struct {
	roots  *store.RootFolders
	mounts *store.ExternalMounts
	ctl    *dockerctl.Controller
	log    *slog.Logger
	mu     sync.Mutex // one folder change at a time: each rewrites the override file from the table
	// bootID names this process. It changes on every start, so a page that saw the old value knows the app has restarted
	// (a folder whose mount point already exists looks Accessible in the old process too, so that alone proves nothing).
	bootID string
}

func newFoldersAPI(db *pgxpool.Pool, ctl *dockerctl.Controller, log *slog.Logger) *foldersAPI {
	if ctl == nil {
		ctl = dockerctl.New(dockerctl.FromEnv(), nil)
	}
	return &foldersAPI{roots: store.NewRootFolders(db), mounts: store.NewExternalMounts(db), ctl: ctl, log: log, bootID: newBootID()}
}

// newBootID returns a random name for this process.
func newBootID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(b)
}

func (f *foldersAPI) routes(mux *http.ServeMux) {
	const p = auth.ManageSettings
	mux.Handle("GET /api/v1/rootfolder", need(f.listRoots, p))
	mux.Handle("POST /api/v1/rootfolder", need(f.addRoot, p))
	mux.Handle("PUT /api/v1/rootfolder/{id}", need(f.updateRoot, p))
	mux.Handle("DELETE /api/v1/rootfolder/{id}", need(f.deleteRoot, p))
	mux.Handle("GET /api/v1/filesystem", need(f.browseData, p))
	mux.Handle("GET /api/v1/settings/externalmounts", need(f.listMounts, p))
	mux.Handle("POST /api/v1/settings/externalmounts", need(f.addMount, p))
	mux.Handle("GET /api/v1/settings/externalmounts/status", need(f.mountStatus, p))
	mux.Handle("GET /api/v1/settings/externalmounts/browse", need(browseHost, p))
	mux.Handle("PATCH /api/v1/settings/externalmounts/{id}", need(f.updateMount, p))
	mux.Handle("DELETE /api/v1/settings/externalmounts/{id}", need(f.deleteMount, p))
}

func (f *foldersAPI) dbFail(w http.ResponseWriter, err error, what string) {
	f.log.Warn("database request failed", "what", what, "err", err)
	writeErr(w, http.StatusInternalServerError, "Unable to "+what+".")
}

// audit logs a change to the folder setup with who made it.
func (f *foldersAPI) audit(r *http.Request, msg string, attrs ...any) {
	user := int64(0)
	if id := identityOf(r); id != nil {
		user = id.User.ID
	}
	f.log.Info("folders: "+msg, append([]any{"user", user}, attrs...)...)
}

// ---- root folders ----

type rootFolderView struct {
	store.RootFolder
	FreeSpace  int64 `json:"freeSpace"`
	TotalSpace int64 `json:"totalSpace"`
	Accessible bool  `json:"accessible"`
	// Empty is true for a folder that can be opened but holds nothing: on Docker Desktop a host path the VM cannot
	// see (a mapped network drive, say) is mounted as an empty folder and would otherwise read as Accessible.
	Empty bool `json:"empty"`
}

// dirEmpty reports whether the directory exists and has no entries.
func dirEmpty(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	_, err = f.Readdirnames(1)
	return err == io.EOF
}

func viewRoot(rf store.RootFolder) rootFolderView {
	v := rootFolderView{RootFolder: rf}
	if isDir(rf.Path) {
		v.Accessible = true
		v.Empty = dirEmpty(rf.Path)
		v.FreeSpace, v.TotalSpace, _ = diskSpace(rf.Path)
	}
	return v
}

func (f *foldersAPI) listRoots(w http.ResponseWriter, r *http.Request) {
	mt := r.URL.Query().Get("mediaType")
	if mt != "" && !store.ValidFolderType(mt) {
		writeErr(w, http.StatusBadRequest, "mediaType must be movie, tv, music or other.")
		return
	}
	rows, err := f.roots.List(r.Context(), mt)
	if err != nil {
		f.dbFail(w, err, "retrieve the root folders")
		return
	}
	out := make([]rootFolderView, len(rows))
	for i, rf := range rows {
		out[i] = viewRoot(rf)
	}
	writeJSON(w, http.StatusOK, out)
}

// overlap names the problem when p is, is inside, or contains a registered root folder of any type ("" if none).
// except is a path to ignore (the folder being edited).
func overlap(p string, existing []store.RootFolder) string {
	for _, e := range existing {
		switch {
		case e.Path == p:
			return "That folder is already a root folder."
		case strings.HasPrefix(p, e.Path+"/"):
			return "That folder is inside the root folder " + e.Path + " (" + e.MediaType + "). Root folders cannot be nested."
		case strings.HasPrefix(e.Path, p+"/"):
			return "That folder contains the root folder " + e.Path + " (" + e.MediaType + "). Root folders cannot be nested."
		}
	}
	return ""
}

type rootBody struct {
	Path      string `json:"path"`
	MediaType string `json:"mediaType"`
	Label     string `json:"label"`
}

func validLabel(s string) bool {
	return len(s) <= 100 && !strings.ContainsFunc(s, func(r rune) bool { return r < ' ' })
}

func (f *foldersAPI) addRoot(w http.ResponseWriter, r *http.Request) {
	var in rootBody
	if !decode(w, r, &in) {
		return
	}
	in.Label = strings.TrimSpace(in.Label)
	if !store.ValidFolderType(in.MediaType) {
		writeErr(w, http.StatusBadRequest, "mediaType must be movie, tv, music or other.")
		return
	}
	if !validLabel(in.Label) {
		writeErr(w, http.StatusBadRequest, "The label can be up to 100 characters.")
		return
	}
	p, err := cleanDataPath(in.Path)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if p == path.Clean(dataRoot) {
		writeErr(w, http.StatusBadRequest, "Pick a folder inside "+p+", not "+p+" itself.")
		return
	}
	info, err := os.Stat(p)
	if err != nil || !info.IsDir() {
		writeErr(w, http.StatusBadRequest, "That path is not a folder this app can see. Map the host folder first in Settings > External Folders.")
		return
	}
	if real, err := evalSymlinks(p); err != nil || !withinData(real) {
		writeErr(w, http.StatusBadRequest, "That folder is outside the data folder.")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	existing, err := f.roots.List(r.Context(), "")
	if err != nil {
		f.dbFail(w, err, "retrieve the root folders")
		return
	}
	if msg := overlap(p, existing); msg != "" {
		writeErr(w, http.StatusConflict, msg)
		return
	}
	rf, err := f.roots.Add(r.Context(), p, in.MediaType, in.Label)
	if errors.Is(err, store.ErrFolderExists) {
		writeErr(w, http.StatusConflict, "That folder is already a root folder.")
		return
	}
	if err != nil {
		f.dbFail(w, err, "add the root folder")
		return
	}
	f.audit(r, "root folder added", "path", p, "mediaType", in.MediaType)
	writeJSON(w, http.StatusCreated, viewRoot(rf))
}

func (f *foldersAPI) updateRoot(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	var in rootBody
	if !decode(w, r, &in) {
		return
	}
	in.Label = strings.TrimSpace(in.Label)
	if !store.ValidFolderType(in.MediaType) || !validLabel(in.Label) {
		writeErr(w, http.StatusBadRequest, "mediaType must be movie, tv, music or other; the label can be up to 100 characters.")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	rf, err := f.roots.Get(r.Context(), id)
	if errors.Is(err, store.ErrFolderNotFound) {
		writeErr(w, http.StatusNotFound, "Root folder not found.")
		return
	}
	if err != nil {
		f.dbFail(w, err, "retrieve the root folder")
		return
	}
	if rf.MediaType != in.MediaType {
		if used, err := rootFolderInUse(r.Context(), rf.Path); err != nil {
			f.dbFail(w, err, "check the root folder")
			return
		} else if used {
			writeErr(w, http.StatusConflict, "Library items still use this folder, so its type cannot change.")
			return
		}
	}
	rf, err = f.roots.Update(r.Context(), id, in.MediaType, in.Label)
	if err != nil {
		f.dbFail(w, err, "update the root folder")
		return
	}
	f.audit(r, "root folder updated", "path", rf.Path, "mediaType", rf.MediaType)
	writeJSON(w, http.StatusOK, viewRoot(rf))
}

func (f *foldersAPI) deleteRoot(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	rf, err := f.roots.Get(r.Context(), id)
	if errors.Is(err, store.ErrFolderNotFound) {
		writeErr(w, http.StatusNotFound, "Root folder not found.")
		return
	}
	if err != nil {
		f.dbFail(w, err, "retrieve the root folder")
		return
	}
	if used, err := rootFolderInUse(r.Context(), rf.Path); err != nil {
		f.dbFail(w, err, "check the root folder")
		return
	} else if used {
		writeErr(w, http.StatusConflict, "Library items still use this folder. Remove or move them first.")
		return
	}
	if err := f.roots.Delete(r.Context(), id); err != nil {
		f.dbFail(w, err, "remove the root folder")
		return
	}
	f.audit(r, "root folder removed", "path", rf.Path)
	w.WriteHeader(http.StatusNoContent)
}

func (f *foldersAPI) browseData(w http.ResponseWriter, r *http.Request) {
	resp, err := listDataDirectory(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// ---- external mounts ----

type mountView struct {
	store.ExternalMount
	ContainerPath string `json:"containerPath"`
	RootFolderID  *int64 `json:"rootFolderId"`
	Accessible    bool   `json:"accessible"`
	Empty         bool   `json:"empty"`
	FreeSpace     int64  `json:"freeSpace"`
	TotalSpace    int64  `json:"totalSpace"`
}

func (f *foldersAPI) mountPath(name string) string { return path.Join(dataRoot, name) }

func (f *foldersAPI) viewMounts(ctx context.Context) ([]mountView, error) {
	ms, err := f.mounts.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]mountView, len(ms))
	for i, m := range ms {
		v := mountView{ExternalMount: m, ContainerPath: f.mountPath(m.Name)}
		if rf, err := f.roots.ByPath(ctx, v.ContainerPath); err == nil {
			v.RootFolderID = &rf.ID
		}
		if isDir(v.ContainerPath) {
			v.Accessible = true
			v.Empty = dirEmpty(v.ContainerPath)
			v.FreeSpace, v.TotalSpace, _ = diskSpace(v.ContainerPath)
		}
		out[i] = v
	}
	return out, nil
}

func (f *foldersAPI) listMounts(w http.ResponseWriter, r *http.Request) {
	out, err := f.viewMounts(r.Context())
	if err != nil {
		f.dbFail(w, err, "retrieve the external folders")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (f *foldersAPI) mountStatus(w http.ResponseWriter, r *http.Request) {
	av := f.ctl.Available(r.Context())
	ms, err := f.viewMounts(r.Context())
	if err != nil {
		f.dbFail(w, err, "retrieve the external folders")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"available": av.Available, "reason": av.Reason, "hostDir": f.ctl.HostDir(), "mounts": ms, "bootId": f.bootID})
}

// requireDocker answers 503 with the reason when External Folders cannot work here, before anything is saved.
func (f *foldersAPI) requireDocker(w http.ResponseWriter, r *http.Request) bool {
	if av := f.ctl.Available(r.Context()); !av.Available {
		writeErr(w, http.StatusServiceUnavailable, av.Reason)
		return false
	}
	return true
}

// apply rewrites the override file from the table and, when restart is set, recreates the app container.
// The recreate is started last and does not wait: it runs in a helper container that pauses a few seconds, so the
// response written after apply returns still reaches the browser before this process is stopped.
func (f *foldersAPI) apply(ctx context.Context, restart bool) (applied bool, msg string, err error) {
	ms, err := f.mounts.List(ctx)
	if err != nil {
		return false, "", err
	}
	cm := make([]dockerctl.Mount, len(ms))
	for i, m := range ms {
		cm[i] = dockerctl.Mount{Name: m.Name, HostPath: m.HostPath}
	}
	skipped, err := f.ctl.WriteMountsOverride(cm)
	if err != nil {
		return false, "", err
	}
	if len(skipped) > 0 {
		f.log.Warn("folders: invalid mappings left out of the override file", "names", skipped)
	}
	if !restart {
		return true, "Saved. No restart needed.", nil
	}
	if err := f.ctl.RecreateApp(ctx); err != nil {
		f.log.Warn("folders: recreating the app failed", "err", err)
		return false, "Saved, but restarting Castrarium failed: " + err.Error() + ". Run `docker compose up -d` on the host to apply it.", nil
	}
	return true, "Saved. Castrarium is restarting to apply the change; the page will reconnect in a few seconds.", nil
}

type mountBody struct {
	Name      string `json:"name"`
	HostPath  string `json:"hostPath"`
	MediaType string `json:"mediaType"`
}

type mountResult struct {
	store.ExternalMount
	ContainerPath string `json:"containerPath"`
	RootFolderID  *int64 `json:"rootFolderId"`
	Applied       bool   `json:"applied"`
	Message       string `json:"message"`
	BootID        string `json:"bootId"` // the process that answered; the page waits for it to change
}

func (f *foldersAPI) addMount(w http.ResponseWriter, r *http.Request) {
	var in mountBody
	if !decode(w, r, &in) {
		return
	}
	if in.MediaType == "" {
		in.MediaType = store.FolderOther
	}
	switch {
	case !dockerctl.ValidName(in.Name):
		writeErr(w, http.StatusBadRequest, "Name must be lowercase letters, numbers, - or _, up to 63 characters, starting with a letter or number.")
		return
	case !store.ValidFolderType(in.MediaType):
		writeErr(w, http.StatusBadRequest, "mediaType must be movie, tv, music or other.")
		return
	}
	if err := dockerctl.ValidateHostPath(in.HostPath); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !f.requireDocker(w, r) {
		return
	}
	ctx := r.Context()
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := f.mountPath(in.Name)
	roots, err := f.roots.List(ctx, "")
	if err != nil {
		f.dbFail(w, err, "retrieve the root folders")
		return
	}
	if msg := overlap(cp, roots); msg != "" {
		writeErr(w, http.StatusConflict, msg)
		return
	}
	existing, err := f.mounts.List(ctx)
	if err != nil {
		f.dbFail(w, err, "retrieve the external folders")
		return
	}
	for _, m := range existing {
		if m.HostPath == in.HostPath {
			writeErr(w, http.StatusConflict, "That host folder is already mapped as "+m.Name+".")
			return
		}
	}
	m, err := f.mounts.Add(ctx, in.Name, in.HostPath, in.MediaType)
	if errors.Is(err, store.ErrFolderExists) {
		writeErr(w, http.StatusConflict, "That name is already in use.")
		return
	}
	if err != nil {
		f.dbFail(w, err, "add the external folder")
		return
	}
	rf, err := f.roots.Upsert(ctx, cp, in.MediaType, in.Name)
	if err != nil {
		_ = f.mounts.Delete(ctx, m.ID)
		f.dbFail(w, err, "register the root folder")
		return
	}
	applied, msg, err := f.apply(ctx, true)
	if err != nil {
		_ = f.roots.DeleteByPath(ctx, cp)
		_ = f.mounts.Delete(ctx, m.ID)
		f.dbFail(w, err, "write the compose override")
		return
	}
	f.audit(r, "external folder added", "name", m.Name, "hostPath", m.HostPath, "mediaType", m.MediaType, "applied", applied)
	writeJSON(w, http.StatusCreated, mountResult{ExternalMount: m, ContainerPath: cp, RootFolderID: &rf.ID, Applied: applied, Message: msg, BootID: f.bootID})
}

type mountPatch struct {
	HostPath  *string `json:"hostPath"`
	MediaType *string `json:"mediaType"`
}

func (f *foldersAPI) updateMount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	var in mountPatch
	if !decode(w, r, &in) {
		return
	}
	if in.HostPath == nil && in.MediaType == nil {
		writeErr(w, http.StatusBadRequest, "Nothing to change: send hostPath and/or mediaType.")
		return
	}
	if in.MediaType != nil && !store.ValidFolderType(*in.MediaType) {
		writeErr(w, http.StatusBadRequest, "mediaType must be movie, tv, music or other.")
		return
	}
	if in.HostPath != nil {
		if err := dockerctl.ValidateHostPath(*in.HostPath); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	ctx := r.Context()
	f.mu.Lock()
	defer f.mu.Unlock()
	m, err := f.mounts.Get(ctx, id)
	if errors.Is(err, store.ErrFolderNotFound) {
		writeErr(w, http.StatusNotFound, "External folder not found.")
		return
	}
	if err != nil {
		f.dbFail(w, err, "retrieve the external folder")
		return
	}
	hostPath, mediaType := m.HostPath, m.MediaType
	if in.HostPath != nil {
		hostPath = *in.HostPath
	}
	if in.MediaType != nil {
		mediaType = *in.MediaType
	}
	restart := hostPath != m.HostPath
	if restart || mediaType != m.MediaType {
		if !f.requireDocker(w, r) {
			return
		}
	}
	cp := f.mountPath(m.Name)
	if mediaType != m.MediaType {
		if used, err := rootFolderInUse(ctx, cp); err != nil {
			f.dbFail(w, err, "check the root folder")
			return
		} else if used {
			writeErr(w, http.StatusConflict, "Library items still use this folder, so its type cannot change.")
			return
		}
	}
	if restart {
		others, err := f.mounts.List(ctx)
		if err != nil {
			f.dbFail(w, err, "retrieve the external folders")
			return
		}
		for _, o := range others {
			if o.ID != m.ID && o.HostPath == hostPath {
				writeErr(w, http.StatusConflict, "That host folder is already mapped as "+o.Name+".")
				return
			}
		}
	}
	m, err = f.mounts.Update(ctx, id, hostPath, mediaType)
	if err != nil {
		f.dbFail(w, err, "update the external folder")
		return
	}
	rf, err := f.roots.Upsert(ctx, cp, mediaType, m.Name)
	if err != nil {
		f.dbFail(w, err, "update the root folder")
		return
	}
	applied, msg := true, "Saved."
	if restart {
		if applied, msg, err = f.apply(ctx, true); err != nil {
			f.dbFail(w, err, "write the compose override")
			return
		}
	}
	f.audit(r, "external folder updated", "name", m.Name, "hostPath", m.HostPath, "mediaType", m.MediaType, "applied", applied)
	writeJSON(w, http.StatusOK, mountResult{ExternalMount: m, ContainerPath: cp, RootFolderID: &rf.ID, Applied: applied, Message: msg, BootID: f.bootID})
}

func (f *foldersAPI) deleteMount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	if !f.requireDocker(w, r) {
		return
	}
	ctx := r.Context()
	f.mu.Lock()
	defer f.mu.Unlock()
	m, err := f.mounts.Get(ctx, id)
	if errors.Is(err, store.ErrFolderNotFound) {
		writeErr(w, http.StatusNotFound, "External folder not found.")
		return
	}
	if err != nil {
		f.dbFail(w, err, "retrieve the external folder")
		return
	}
	cp := f.mountPath(m.Name)
	if used, err := rootFolderInUse(ctx, cp); err != nil {
		f.dbFail(w, err, "check the root folder")
		return
	} else if used {
		writeErr(w, http.StatusConflict, "Library items still use this folder. Remove or move them first.")
		return
	}
	if err := f.mounts.Delete(ctx, id); err != nil {
		f.dbFail(w, err, "remove the external folder")
		return
	}
	if err := f.roots.DeleteByPath(ctx, cp); err != nil {
		f.log.Warn("folders: removing the root folder of an external folder failed", "path", cp, "err", err)
	}
	applied, msg, err := f.apply(ctx, true)
	if err != nil {
		f.dbFail(w, err, "write the compose override")
		return
	}
	f.audit(r, "external folder removed", "name", m.Name, "hostPath", m.HostPath, "applied", applied)
	writeJSON(w, http.StatusOK, map[string]any{"applied": applied, "message": msg, "bootId": f.bootID})
}
