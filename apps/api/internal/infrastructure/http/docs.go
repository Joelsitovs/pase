package httpinfra

import (
	"net/http"
	"os"
	"path/filepath"
)

const scalarDocsHTML = `<!doctype html>
<html lang="es">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>Pase · Documentación de la API</title>
    <style>
      html, body { margin: 0; background: #070b12; color: #e8eef7; }
    </style>
  </head>
  <body>
    <div id="app"></div>
    <script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference"></script>
    <script>
      Scalar.createApiReference('#app', {
        url: '/openapi.yaml',
        darkMode: true,
        hideDarkModeToggle: false,
        theme: 'deepSpace',
        metaData: { title: 'Pase · API v1' }
      })
    </script>
  </body>
</html>
`

func (s *Server) openAPISpec(w http.ResponseWriter, _ *http.Request) {
	path := FindOpenAPIPath()
	body, err := os.ReadFile(path)
	if err != nil {
		writeJSON(w, http.StatusNotFound, errorBody{Error: "Especificación OpenAPI no encontrada"})
		return
	}
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (s *Server) scalarDocs(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(scalarDocsHTML))
}

func FindOpenAPIPath() string {
	if c := os.Getenv("OPENAPI_PATH"); c != "" {
		return c
	}
	wd, err := os.Getwd()
	if err != nil {
		return "openapi.yaml"
	}
	dir := wd
	for i := 0; i < 8; i++ {
		candidates := []string{
			filepath.Join(dir, "openapi.yaml"),
			filepath.Join(dir, "apps/api/openapi.yaml"),
		}
		for _, c := range candidates {
			if st, err := os.Stat(c); err == nil && !st.IsDir() {
				return c
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	if st, err := os.Stat("/app/openapi.yaml"); err == nil && !st.IsDir() {
		return "/app/openapi.yaml"
	}
	return "openapi.yaml"
}
