#pragma once
#include <stdint.h>

typedef struct Mesin Mesin;

// Semua fungsi mengembalikan NULL kalau berhasil, atau pesan galat yang harus dibebaskan pemanggilnya.
char *mesin_pustaka(const char *letak);
char *mesin_buka(const char *folder, int jalur, Mesin **hasil);
void mesin_tutup(Mesin *m);
// Dari langkah yang ada, hanya terarah langkah pertama yang memakai arahan teks penuh, dan itu dua kali lebih lama.
// wav berisi n sampel float yang harus dibebaskan pemanggilnya.
char *mesin_ucap(Mesin *m, const int64_t *huruf, int64_t n_huruf, const float *ttl, const int64_t *ttl_dim, const float *dp, const int64_t *dp_dim,
	int langkah, int terarah, float pangkat, float cepat, uint64_t benih, float **wav, int64_t *n);
// Menghentikan ucapan yang sedang dibuat, di antara dua langkah.
void mesin_batal(Mesin *m, int batal);
