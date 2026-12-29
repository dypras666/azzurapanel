//go:build cgo && (linux || darwin)

// Menjalankan empat bagian Supertonic 3 lewat API C ONNX Runtime.
//
// Yang membuatnya hemat: berkas modelnya dipetakan (mmap), bukan disalin ke RAM, jadi Linux boleh melepasnya kapan saja;
// memori kerjanya langsung dikembalikan sesudah dipakai, bukan ditimbun; dan hanya satu ucapan yang dibuat pada satu waktu.
#include "mesin.h"
#include "ort/onnxruntime_c_api.h"
#include <dlfcn.h>
#include <math.h>
#include <stdatomic.h>
#include <stdio.h>
#ifdef __GLIBC__
#include <malloc.h>
#endif

enum { HZ = 44100, POTONG = 512 * 6, DIM = 24 * 6, BAGIAN = 4 }; // dari tts.json
enum { MAKS_DETIK = 60, MAKS_L = MAKS_DETIK * HZ / POTONG + 1 };
#define ARAHAN 4.0f // bobot arahan teks bawaan modelnya
enum { DURASI, TEKS, PENEBAK, VOKODER };
static const char *NAMA[BAGIAN] = {"duration_predictor", "text_encoder", "vector_estimator", "vocoder"};
static const OrtApi *A;

struct Mesin {
	OrtEnv *env;
	OrtMemoryInfo *ram;
	OrtSession *sesi[BAGIAN];
	atomic_int batal;
};

static char *galat(OrtStatus *s) {
	if (!s) return NULL;
	char *p = strdup(A->GetErrorMessage(s));
	A->ReleaseStatus(s);
	return p;
}
#define COBA(x) do { if ((g = galat(x))) goto selesai; } while (0)

char *mesin_pustaka(const char *letak) {
	void *p = dlopen(letak, RTLD_NOW | RTLD_LOCAL);
	if (!p) return strdup(dlerror());
	const OrtApiBase *(*ambil)(void) = (const OrtApiBase *(*)(void))dlsym(p, "OrtGetApiBase");
	if (!ambil || !(A = ambil()->GetApi(ORT_API_VERSION))) return strdup("versi ONNX Runtime tidak cocok");
#ifdef __GLIBC__
	// Selama satu ucapan, memori yang dibebaskan dipakai ulang tanpa bolak-balik ke sistem. Sesudahnya malloc_trim mengembalikan semuanya.
	mallopt(M_MMAP_THRESHOLD, 32 << 20);
	mallopt(M_TRIM_THRESHOLD, 512 << 20);
	mallopt(M_ARENA_MAX, 2);
#endif
	return NULL;
}

char *mesin_buka(const char *folder, int jalur, Mesin **hasil) {
	char *g = NULL, letak[1024];
	OrtSessionOptions *o = NULL;
	Mesin *m = calloc(1, sizeof *m);
	if (!m) return strdup("memori habis");
	COBA(A->CreateEnv(ORT_LOGGING_LEVEL_ERROR, "suara", &m->env));
	COBA(A->CreateCpuMemoryInfo(OrtArenaAllocator, OrtMemTypeDefault, &m->ram));
	COBA(A->CreateSessionOptions(&o));
	COBA(A->SetIntraOpNumThreads(o, jalur));
	COBA(A->SetInterOpNumThreads(o, 1));
	COBA(A->DisableCpuMemArena(o));
	COBA(A->DisableMemPattern(o));
	COBA(A->AddSessionConfigEntry(o, "session.use_memory_mapped_ort_model", "1"));
	COBA(A->AddSessionConfigEntry(o, "session.use_ort_model_bytes_for_initializers", "1"));
	for (int i = 0; i < BAGIAN; i++) {
		if (getenv("PROFIL")) { // untuk suara ukur: waktu tiap hitungan ditulis ke folder ini
			snprintf(letak, sizeof letak, "%s/%s", getenv("PROFIL"), NAMA[i]);
			COBA(A->EnableProfiling(o, letak));
		}
		snprintf(letak, sizeof letak, "%s/%s.ort", folder, NAMA[i]);
		COBA(A->CreateSession(m->env, letak, o, &m->sesi[i]));
	}
selesai:
	if (o) A->ReleaseSessionOptions(o);
	if (g) mesin_tutup(m);
	else *hasil = m;
	return g;
}

void mesin_tutup(Mesin *m) {
	if (!m) return;
	for (int i = 0; i < BAGIAN; i++) if (m->sesi[i]) A->ReleaseSession(m->sesi[i]);
	if (m->ram) A->ReleaseMemoryInfo(m->ram);
	if (m->env) A->ReleaseEnv(m->env);
	free(m);
#ifdef __GLIBC__
	malloc_trim(0);
#endif
}

void mesin_batal(Mesin *m, int batal) { atomic_store(&m->batal, batal); }

static char *tensor(Mesin *m, const void *isi, const int64_t *dim, int n, int bulat, OrtValue **v) {
	size_t b = 1;
	for (int i = 0; i < n; i++) b *= (size_t)dim[i];
	return galat(A->CreateTensorWithDataAsOrtValue(m->ram, (void *)isi, b * (bulat ? 8 : 4), dim, n,
		bulat ? ONNX_TENSOR_ELEMENT_DATA_TYPE_INT64 : ONNX_TENSOR_ELEMENT_DATA_TYPE_FLOAT, v));
}
#define TENSOR(v, isi, bulat, ...) do { const int64_t d_[] = {__VA_ARGS__}; if ((g = tensor(m, isi, d_, sizeof d_ / sizeof *d_, bulat, v))) goto selesai; } while (0)

static char *jalankan(Mesin *m, int bagian, const char *const *nama, const OrtValue *const *isi, int n, const char *keluar, OrtValue **hasil) {
	return galat(A->Run(m->sesi[bagian], NULL, nama, isi, n, &keluar, 1, hasil));
}

static double acak(uint64_t *s) { // splitmix64, hasilnya di antara 0 dan 1
	uint64_t z = (*s += 0x9e3779b97f4a7c15ull);
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9ull;
	z = (z ^ (z >> 27)) * 0x94d049bb133111ebull;
	return ((z ^ (z >> 31)) >> 11) * 0x1.0p-53;
}

char *mesin_ucap(Mesin *m, const int64_t *huruf, int64_t n_huruf, const float *ttl, const int64_t *ttl_dim, const float *dp, const int64_t *dp_dim,
	int langkah, int terarah, float pangkat, float cepat, uint64_t benih, float **wav, int64_t *n) {
	char *g = NULL;
	OrtValue *vh = 0, *vmt = 0, *vttl = 0, *vdp = 0, *vdur = 0, *vteks = 0, *vml = 0, *vjml = 0, *vke = 0, *vsal = 0, *vx = 0, *vbaru = 0, *vwav = 0;
	OrtTensorTypeAndShapeInfo *info = NULL;
	float *satu = NULL, *x = NULL, *p, jumlah = 1, ke = 0;
	int64_t salinan = 2;
	size_t ada;

	int64_t n_satu = n_huruf > MAKS_L ? n_huruf : MAKS_L; // topeng teks dan topeng suara sama-sama berisi angka 1
	if (!(satu = malloc(n_satu * sizeof *satu))) { g = strdup("memori habis"); goto selesai; }
	for (int64_t i = 0; i < n_satu; i++) satu[i] = 1;
	TENSOR(&vh, huruf, 1, 1, n_huruf);
	TENSOR(&vmt, satu, 0, 1, 1, n_huruf);
	TENSOR(&vttl, ttl, 0, ttl_dim[0], ttl_dim[1], ttl_dim[2]);
	TENSOR(&vdp, dp, 0, dp_dim[0], dp_dim[1], dp_dim[2]);
	if ((g = jalankan(m, DURASI, (const char *[]){"text_ids", "style_dp", "text_mask"}, (const OrtValue *[]){vh, vdp, vmt}, 3, "duration", &vdur))) goto selesai;
	if ((g = jalankan(m, TEKS, (const char *[]){"text_ids", "style_ttl", "text_mask"}, (const OrtValue *[]){vh, vttl, vmt}, 3, "text_emb", &vteks))) goto selesai;
	COBA(A->GetTensorMutableData(vdur, (void **)&p));
	double detik = p[0] / cepat;
	if (!(detik > 0 && detik < MAKS_DETIK)) { g = strdup("panjang ucapannya tidak wajar"); goto selesai; }
	int64_t sampel = (int64_t)(detik * HZ), L = (sampel + POTONG - 1) / POTONG;

	if (!(x = malloc(DIM * L * sizeof *x))) { g = strdup("memori habis"); goto selesai; }
	for (int64_t i = 0; i < DIM * L; i++) {
		double u = acak(&benih);
		x[i] = (float)(sqrt(-2 * log(u < 1e-10 ? 1e-10 : u)) * cos(2 * 3.14159265358979 * acak(&benih)));
	}
	TENSOR(&vml, satu, 0, 1, 1, L);
	TENSOR(&vjml, &jumlah, 0, 1);
	TENSOR(&vke, &ke, 0, 1);
	TENSOR(&vsal, &salinan, 1, 1);
	TENSOR(&vx, x, 0, 1, DIM, L);
	for (int i = 0; i < langkah; i++) {
		if (atomic_load(&m->batal)) { g = strdup("dibatalkan"); goto selesai; }
		// Langkah awal lebih rapat, karena bentuk ucapannya ditentukan di sana.
		ke = powf((float)i / langkah, pangkat);
		float lebar = powf((float)(i + 1) / langkah, pangkat) - ke;
		salinan = i < terarah ? 2 : 1;
		if ((g = jalankan(m, PENEBAK, (const char *[]){"noisy_latent", "text_emb", "style_ttl", "text_mask", "latent_mask", "total_step", "current_step", "salinan"},
			(const OrtValue *[]){vx, vteks, vttl, vmt, vml, vjml, vke, vsal}, 8, "kecepatan", &vbaru))) goto selesai;
		COBA(A->GetTensorMutableData(vbaru, (void **)&p));
		const float *tanpa = p + DIM * L;
		for (int64_t k = 0; k < DIM * L; k++) x[k] += lebar * (salinan == 2 ? ARAHAN * p[k] - (ARAHAN - 1) * tanpa[k] : p[k]);
		A->ReleaseValue(vbaru), vbaru = NULL;
	}
	if (atomic_load(&m->batal)) { g = strdup("dibatalkan"); goto selesai; }
	A->ReleaseValue(vteks), vteks = NULL;
	if ((g = jalankan(m, VOKODER, (const char *[]){"latent"}, (const OrtValue *[]){vx}, 1, "wav_tts", &vwav))) goto selesai;
	COBA(A->GetTensorTypeAndShape(vwav, &info));
	COBA(A->GetTensorShapeElementCount(info, &ada));
	COBA(A->GetTensorMutableData(vwav, (void **)&p));
	*n = sampel < (int64_t)ada ? sampel : (int64_t)ada;
	if (!(*wav = malloc(*n * sizeof **wav))) { g = strdup("memori habis"); goto selesai; }
	memcpy(*wav, p, *n * sizeof **wav);
selesai:;
	OrtValue *semua[] = {vh, vmt, vttl, vdp, vdur, vteks, vml, vjml, vke, vsal, vx, vbaru, vwav};
	for (size_t i = 0; i < sizeof semua / sizeof *semua; i++) if (semua[i]) A->ReleaseValue(semua[i]);
	if (info) A->ReleaseTensorTypeAndShapeInfo(info);
	free(satu), free(x);
#ifdef __GLIBC__
	malloc_trim(0);
#endif
	return g;
}
