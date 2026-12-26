<?php
declare(strict_types=1);

/** Server web bawaan PHP yang menjalankan aplikasi ini di porta kosong. */
final class ServerUji
{
    public readonly string $alamat;
    public readonly string $log;
    /** @var resource */
    private $proses;

    /** @param array<string, string> $lingkungan */
    public function __construct(array $lingkungan)
    {
        $s = stream_socket_server('tcp://127.0.0.1:0');
        $porta = (string) substr((string) strrchr(stream_socket_get_name($s, false), ':'), 1);
        fclose($s);
        $this->alamat = "http://127.0.0.1:$porta";
        $this->log = (string) tempnam(sys_get_temp_dir(), 'uji');
        $web = dirname(__DIR__) . '/public';
        $this->proses = proc_open([PHP_BINARY, '-d', 'error_log=', '-d', 'log_errors=1', '-S', "127.0.0.1:$porta", '-t', $web, "$web/index.php"], [['file', PHP_OS_FAMILY === 'Windows' ? 'NUL' : '/dev/null', 'r'], ['file', $this->log, 'w'], ['redirect', 1]], $pipa, null, $lingkungan + getenv());
        for ($i = 0; $i < 100; $i++) {
            if (($s = @fsockopen('127.0.0.1', (int) $porta, timeout: 1)) !== false) {
                fclose($s);
                return;
            }
            usleep(50_000);
        }
        throw new RuntimeException('server uji tidak mau jalan: ' . file_get_contents($this->log));
    }

    public function tutup(): void
    {
        proc_terminate($this->proses);
        proc_close($this->proses);
        unlink($this->log);
    }
}

/** Peramban kecil: menyimpan kuki, mengirim JSON, dan membaca jawabannya. */
final class Peramban
{
    /** @var array<string, string> */
    public array $kuki = [];
    /** @var list<string> */
    public array $kepala = [];
    public string $mentah = '';

    public function __construct(private readonly string $alamat)
    {
    }

    public function masuk(string $nama, string $sandi = Alas::SANDI): self
    {
        [$status, $isi] = $this->minta('POST', 'masuk', ['nama' => $nama, 'sandi' => $sandi]);
        return $status === 200 ? $this : throw new UjiGagal("$nama tidak bisa masuk: $status $isi[galat]");
    }

    /** @param array<string, string> $kepala @return array{int, mixed} status dan isi yang sudah dibaca */
    public function minta(string $metode, string $jalur, mixed $isi = null, array $kepala = []): array
    {
        [$status] = $this->ambil($metode, "/api/$jalur", $isi === null && $metode === 'GET' ? '' : json_encode($isi ?? new stdClass(), JSON_THROW_ON_ERROR), $kepala + ['Content-Type' => 'application/json']);
        return json_validate($this->mentah) ? [$status, json_decode($this->mentah, true)] : throw new UjiGagal("$metode $jalur tidak menjawab dengan JSON: $status " . substr($this->mentah, 0, 300));
    }

    /** @param array<string, string> $kepala @return array{int, string} */
    public function ambil(string $metode, string $jalur, string $badan = '', array $kepala = []): array
    {
        $kepala += $this->kuki === [] ? [] : ['Cookie' => implode('; ', array_map(static fn(string $k, string $v): string => "$k=$v", array_keys($this->kuki), $this->kuki))];
        $this->mentah = (string) @file_get_contents($this->alamat . $jalur, false, stream_context_create(['http' => ['method' => $metode, 'content' => $badan, 'ignore_errors' => true, 'follow_location' => 0, 'timeout' => 120,
            'header' => array_map(static fn(string $k, string $v): string => "$k: $v", array_keys($kepala), $kepala)]]));
        $this->kepala = ($http_response_header ?? []) ?: throw new UjiGagal("$metode $jalur tidak dijawab");
        foreach ($this->kepala as $k) {
            if (preg_match('/^Set-Cookie: ([^=]+)=([^;]*)/i', $k, $m)) {
                $this->kuki[$m[1]] = $m[2];
            }
        }
        return [(int) substr($this->kepala[0], 9, 3), $this->mentah];
    }

    public function kepala(string $nama): string
    {
        foreach ($this->kepala as $k) {
            if (stripos($k, "$nama:") === 0) {
                return trim(substr($k, strlen($nama) + 1));
            }
        }
        return '';
    }
}
