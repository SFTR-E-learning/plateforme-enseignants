package server

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"plateforme/internal/security"
	"plateforme/internal/store"
)

var allowedExts = map[string]string{
	".pdf": "application/pdf", ".png": "image/png", ".jpg": "image/jpeg",
	".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
	".mp4": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".ppt":  "application/vnd.ms-powerpoint",
	".key":  "application/octet-stream",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
}

// POST /api/uploads (multipart, field "file"): master teachers only.
func (a *App) routeUploads(w http.ResponseWriter, r *http.Request, parts []string) {
	if seg(parts, 2) != "" {
		if r.Method == http.MethodGet && seg(parts, 2) == "mine" {
			a.myUploads(w, r)
			return
		}
		writeErr(w, http.StatusNotFound, "Route inconnue.")
		return
	}
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "Methode non autorisee.")
		return
	}
	u := a.authRole(w, r, "master_teacher")
	if u == nil {
		return
	}
	// cap the body before parsing so an oversized upload cannot stream gigabytes
	// into a temp file before any size check runs
	r.Body = http.MaxBytesReader(w, r.Body, a.MaxUploadSize+(64<<10))
	if err := r.ParseMultipartForm(a.MaxUploadSize); err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, "Fichier trop volumineux (limite: 15 Mo).")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Aucun fichier recu (champ: file).")
		return
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(hdr.Filename))
	mime, ok := allowedExts[ext]
	if !ok {
		writeErr(w, http.StatusBadRequest, "Type de fichier non autorise (PDF, images, video, presentation attendus).")
		return
	}
	if hdr.Size <= 0 || hdr.Size > a.MaxUploadSize {
		writeErr(w, http.StatusBadRequest, "Taille de fichier invalide (limite: 15 Mo).")
		return
	}
	id := security.NewTokenID()
	name := fmt.Sprintf("%s%s", id, ext)
	dst := filepath.Join(a.uploadsDir, name)
	out, err := os.Create(dst)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Erreur de stockage.")
		return
	}
	n, err := io.Copy(out, io.LimitReader(file, a.MaxUploadSize+1))
	closeErr := out.Close()
	if err != nil || n > a.MaxUploadSize || closeErr != nil {
		os.Remove(dst)
		writeErr(w, http.StatusBadRequest, "Echec de l'enregistrement du fichier.")
		return
	}
	meta := &store.FileMeta{
		ID: id, OwnerID: u.ID, OrigName: sanitizeName(hdr.Filename),
		Stored: name, Ext: strings.TrimPrefix(ext, "."), Size: n,
		CreatedAt: time.Now().UTC(),
	}
	a.db.PutFileMeta(meta)
	a.db.Save()
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"id": meta.ID, "name": meta.OrigName, "size": meta.Size,
		"ext": meta.Ext, "content_type": mime,
	})
}

func sanitizeName(s string) string {
	s = filepath.Base(s)
	s = strings.ReplaceAll(s, "/", "-")
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}

func (a *App) myUploads(w http.ResponseWriter, r *http.Request) {
	u := a.authRole(w, r, "master_teacher")
	if u == nil {
		return
	}
	out := []map[string]interface{}{}
	for _, f := range a.db.ListFileMetas() {
		if f.OwnerID == u.ID {
			out = append(out, map[string]interface{}{
				"id": f.ID, "name": f.OrigName, "size": f.Size, "ext": f.Ext,
			})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// GET /api/files/{id}: download, owner or paid buyer of a plan using it.
func (a *App) routeFiles(w http.ResponseWriter, r *http.Request, parts []string) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "Methode non autorisee.")
		return
	}
	id := seg(parts, 2)
	if id == "" {
		writeErr(w, http.StatusNotFound, "Fichier inconnu.")
		return
	}
	u := a.auth(w, r)
	if u == nil {
		return
	}
	meta := a.db.GetFileMeta(id)
	if meta == nil {
		writeErr(w, http.StatusNotFound, "Fichier inconnu.")
		return
	}
	allowed := meta.OwnerID == u.ID || a.isAdmin(u)
	if !allowed {
		// A buyer downloads a file only through a paid order on a plan that
		// ships it and whose author owns the file. "A published plan mentions
		// the file" is not enough: attaching a stolen FileID must not unlock it.
		for _, p := range a.db.ListPlans() {
			if p.Status != "published" || p.AuthorID != meta.OwnerID {
				continue
			}
			for _, m := range p.Materials {
				if m.FileID == id && a.isPaidBuyer(u.ID, p.ID) {
					allowed = true
				}
			}
		}
	}
	if !allowed {
		writeErr(w, http.StatusForbidden, "Ce fichier est reserve a l'auteur et aux acheteurs.")
		return
	}
	path := filepath.Join(a.uploadsDir, meta.Stored)
	ctype := allowedExts["."+strings.ToLower(meta.Ext)]
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	f, err := os.Open(path)
	if err != nil {
		writeErr(w, http.StatusNotFound, "Fichier absent du disque.")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", contentDisposition(meta.OrigName))
	io.Copy(w, f)
}

// contentDisposition builds an attachment header from an untrusted original
// name: quotes, backslashes, slashes and control characters are stripped from
// the quoted fallback, and the exact name travels in RFC 5987 filename*.
func contentDisposition(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r < 0x20 || r == 0x7f || r == '"' || r == '\\' || r == '/' {
			continue
		}
		b.WriteRune(r)
	}
	fallback := strings.TrimSpace(b.String())
	if fallback == "" {
		fallback = "fichier"
	}
	return fmt.Sprintf("attachment; filename=\"%s\"; filename*=UTF-8''%s", fallback, url.PathEscape(name))
}

// randHex is used for transfer confirmation codes and webhook state.
func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}
