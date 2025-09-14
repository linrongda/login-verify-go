package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/image/bmp"
)

var (
	templates [][]float64
	site      = []int{2, 12, 32, 42}
	width     = 6
	imgHeight int
)

func main() {
	execPath, _ := os.Getwd()
	dataDir := filepath.Join(execPath, "LoginVerifycode", "data")
	if err := loadTemplates(dataDir); err != nil {
		log.Fatalf("failed to load templates: %v", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", healthHandler)
	mux.HandleFunc("/api/v1/jwch/user/validateCode", validateCodeHandlerV1)
	mux.HandleFunc("/api/login/validateCode", validateCodeHandlerV2)

	addr := ":" + getEnv("PORT", "8081")
	srv := &http.Server{
		Addr:         addr,
		Handler:      loggingMiddleware(limitBodySize(mux, 5<<20)), // 5MB
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}
	log.Printf("listening on %s", addr)
	log.Fatal(srv.ListenAndServe())
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func validateCodeHandlerV1(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseMultipartForm(5 << 20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"code": "400", "message": "bad request"})
		return
	}
	imageStr := r.FormValue("image")
	res, err := utilLoginValidateCode(imageStr)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"code": "500", "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"code": "200", "message": "success", "data": strconv.Itoa(res)})
}

func validateCodeHandlerV2(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	imageStr := r.FormValue("validateCode")
	res, err := utilLoginValidateCode(imageStr)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": strconv.Itoa(res)})
}

func utilLoginValidateCode(imageString string) (int, error) {
	if imageString == "" {
		return 0, fmt.Errorf("empty image string")
	}
	if strings.Contains(imageString, ",") {
		parts := strings.SplitN(imageString, ",", 2)
		imageString = parts[1]
	}
	decoded, err := base64.StdEncoding.DecodeString(imageString)
	if err != nil {
		return 0, err
	}

	fullImg, _, err := image.Decode(bytes.NewReader(decoded))
	if err != nil {
		// try bmp decode directly
		fr := bytes.NewReader(decoded)
		imgBmp, err2 := bmp.Decode(fr)
		if err2 != nil {
			return 0, fmt.Errorf("decode image failed: %v / %v", err, err2)
		}
		fullImg = imgBmp
	}

	gray := imageToGray(fullImg)
	digits := preprocessAndRecognize(gray)
	if len(digits) != 4 {
		return 0, fmt.Errorf("recognize returned invalid length %d", len(digits))
	}
	res := digits[0]*10 + digits[1] + digits[2]*10 + digits[3]
	return res, nil
}

func preprocessAndRecognize(gray *image.Gray) []int {
	h := gray.Bounds().Dy()
	w := gray.Bounds().Dx()
	if imgHeight == 0 {
		imgHeight = h
	}
	indices := site
	out := make([]int, 0, len(indices))
	for _, s := range indices {
		if s+width > w {
			out = append(out, 0)
			continue
		}
		v := make([]float64, 0, h*width)
		for y := 0; y < h; y++ {
			for x := s; x < s+width; x++ {
				p := gray.GrayAt(x, y).Y
				var val float64
				if p > 250 {
					val = 0.0
				} else {
					val = 255.0
				}
				v = append(v, val)
			}
		}
		idx := argmaxCosineSimilarity(v, templates)
		out = append(out, idx)
	}
	return out
}

func argmaxCosineSimilarity(v []float64, templates [][]float64) int {
	best := 0
	bestScore := -1.0
	for i, t := range templates {
		score := cosineSimilarityAdjusted(v, t)
		if score > bestScore {
			bestScore = score
			best = i
		}
	}
	return best
}

func cosineSimilarityAdjusted(a, b []float64) float64 {
	la := len(a)
	lb := len(b)
	min := la
	if lb < min {
		min = lb
	}
	var sum, norma, normb float64
	for i := 0; i < min; i++ {
		sum += a[i] * b[i]
		norma += a[i] * a[i]
		normb += b[i] * b[i]
	}
	if norma == 0 || normb == 0 {
		return 0.5
	}
	res := sum / (math.Sqrt(norma) * math.Sqrt(normb))
	return 0.5 + 0.5*res
}

func loadTemplates(dataDir string) error {
	templates = nil
	for i := 0; i < 9; i++ {
		p := filepath.Join(dataDir, fmt.Sprintf("num_%d.bmp", i))
		f, err := os.Open(p)
		if err != nil {
			return fmt.Errorf("open template %s failed: %v", p, err)
		}
		img, err := bmp.Decode(f)
		f.Close()
		if err != nil {
			return fmt.Errorf("decode bmp %s failed: %v", p, err)
		}
		b := img.Bounds()
		h := b.Dy()
		w := b.Dx()
		if imgHeight == 0 {
			imgHeight = h
		}
		vec := make([]float64, 0, h*w)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				c := color.GrayModel.Convert(img.At(x, y)).(color.Gray)
				vec = append(vec, float64(c.Y))
			}
		}
		templates = append(templates, vec)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func getEnv(k, def string) string {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	return v
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}

func limitBodySize(next http.Handler, n int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, n)
		next.ServeHTTP(w, r)
	})
}

func imageToGray(img image.Image) *image.Gray {
	b := img.Bounds()
	g := image.NewGray(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.GrayModel.Convert(img.At(x, y)).(color.Gray)
			g.SetGray(x, y, c)
		}
	}
	return g
}
