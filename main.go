package main

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// --- 1. Konfigurasi Database ---
// Ganti dengan string koneksi PostgreSQL Anda
// Format: "postgres://USER:PASSWORD@HOST:PORT/DATABASE"
const dbConnectionString = "postgres://postgres:postgres@localhost:5432/uts_iot" // <--- GANTI INI

// --- 2. Definisikan Struktur JSON Output ---
// Nama field harus diawali huruf besar agar bisa di-export ke JSON
// `json:"..."` tag digunakan untuk mencocokkan nama key di output JSON

type ApiOutput struct {
	SuhuMax      float64     `json:"suhumax"`
	SuhuMin      float64     `json:"suhumin"`
	SuhuRata     float64     `json:"suhurata"`
	MaxRecords   []MaxRecord `json:"nilai_suhu_max_humid_max"`
	MonthYearMax []MonthYear `json:"month_year_max"`
}

type MaxRecord struct {
	Idx       int    `json:"idx"`
	Suhu      int    `json:"suhun"`      // Di JSON contoh adalah integer
	Humid     int    `json:"humid"`      // Di JSON contoh adalah integer
	Kecerahan int    `json:"kecerahan"`
	Timestamp string `json:"timestamp"` // Format "YYYY-MM-DD HH:MM:SS"
}

type MonthYear struct {
	MonthYear string `json:"month_year"` // Format "M-YYYY"
}

// --- 3. Buat Database Pool ---
// Kita buat sebagai variabel global agar bisa diakses oleh handler
var dbpool *pgxpool.Pool

func main() {
	// Koneksi ke database
	var err error
	dbpool, err = pgxpool.New(context.Background(), dbConnectionString)
	if err != nil {
		log.Fatalf("Tidak bisa terhubung ke database: %v\n", err)
	}
	defer dbpool.Close()

	log.Println("Berhasil terhubung ke PostgreSQL!")

	// Definisikan handler untuk API
	http.HandleFunc("/api/sensor", getSensorData)

	// Jalankan server
	log.Println("Server berjalan di http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

// --- 4. Fungsi Handler API ---
func getSensorData(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	// Siapkan struct output
	output := ApiOutput{
		MaxRecords:   make([]MaxRecord, 0), // Inisialisasi slice agar tidak 'null' di JSON
		MonthYearMax: make([]MonthYear, 0), // Inisialisasi slice
	}

	// --- 5. Query 1: Ambil Statistik (Max, Min, Avg) ---
	sqlStats := `SELECT
					MAX(suhu),
					MIN(suhu),
					AVG(suhu)
				 FROM data_sensor`

	// Kita butuh variabel untuk menampung hasil query
	var maxSuhu, minSuhu, avgSuhu float64

	// Jalankan query. Gunakan QueryRow karena kita tahu hanya ada 1 baris hasil
	err := dbpool.QueryRow(context.Background(), sqlStats).Scan(&maxSuhu, &minSuhu, &avgSuhu)
	if err != nil {
		http.Error(w, "Gagal mengambil statistik: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Masukkan ke output, bulatkan rata-rata sesuai contoh
	output.SuhuMax = maxSuhu
	output.SuhuMin = minSuhu
	output.SuhuRata = math.Round(avgSuhu*100) / 100 // Bulatkan ke 2 desimal (cth: 28.35)

	// --- 6. Query 2: Ambil Data Lengkap di Suhu Maksimum ---
	sqlMaxRecords := `SELECT id, suhu, humidity, lux, "timestamp"
					  FROM data_sensor
					  WHERE suhu = $1` // $1 adalah placeholder untuk parameter

	// Jalankan query. Gunakan Query (bukan QueryRow) karena hasilnya bisa banyak
	rows, err := dbpool.Query(context.Background(), sqlMaxRecords, maxSuhu)
	if err != nil {
		http.Error(w, "Gagal mengambil data max: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close() // Selalu tutup rows setelah selesai

	uniqueMonthYears := make(map[string]bool) // Gunakan map untuk mencatat month-year unik

	// Looping untuk setiap baris hasil query
	for rows.Next() {
		// Variabel untuk menampung data dari database
		var id, lux int
		var suhu, humidity float64 // Dari DB masih float
		var timestamp time.Time

		err := rows.Scan(&id, &suhu, &humidity, &lux, &timestamp)
		if err != nil {
			http.Error(w, "Gagal scan baris: "+err.Error(), http.StatusInternalServerError)
			return
		}

		// Buat record untuk JSON
		record := MaxRecord{
			Idx:       id,
			Suhu:      int(suhu),     // Ubah ke int sesuai contoh JSON
			Humid:     int(humidity), // Ubah ke int sesuai contoh JSON
			Kecerahan: lux,
			Timestamp: timestamp.Format("2006-01-02 15:04:05"), // Format timestamp Go
		}

		output.MaxRecords = append(output.MaxRecords, record)

		// --- 7. Ekstraksi Month-Year ---
		// Format: "9-2010" -> "n-Y" di PHP -> "1-2006" di Go
		monthYearStr := timestamp.Format("1-2006")
		uniqueMonthYears[monthYearStr] = true // Masukkan ke map
	}

	// --- 8. Format Array 'month_year_max' ---
	for myStr := range uniqueMonthYears {
		output.MonthYearMax = append(output.MonthYearMax, MonthYear{MonthYear: myStr})
	}

	// --- 9. Tampilkan Hasil sebagai JSON ---
	w.Header().Set("Content-Type", "application/json")
	// Encode output struct ke JSON dan kirim sebagai response
	// Gunakan json.NewEncoder untuk efisiensi
	if err := json.NewEncoder(w).Encode(output); err != nil {
		http.Error(w, "Gagal encode JSON: "+err.Error(), http.StatusInternalServerError)
	}
}