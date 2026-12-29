"""Mengubah model Supertonic 3 menjadi bentuk yang bisa langsung dipetakan ke memori.

python3 siapkan.py <folder supertonic> <folder hasil>
Folder supertonic berisi onnx/*.onnx, onnx/unicode_indexer.json, dan voice_styles/*.json. Butuh paket onnxruntime.
"""
import array, json, pathlib, sys, unicodedata
import onnxruntime as ort
import bedah

asal, hasil = map(pathlib.Path, sys.argv[1:])
hasil.mkdir(parents=True, exist_ok=True)
for n in ("duration_predictor", "text_encoder", "vector_estimator", "vocoder"):
    o = ort.SessionOptions()
    o.log_severity_level = 3
    o.graph_optimization_level = ort.GraphOptimizationLevel.ORT_ENABLE_EXTENDED  # tidak terikat jenis prosesor
    o.optimized_model_filepath = str(hasil / f"{n}.ort")
    o.add_session_config_entry("session.save_model_format", "ORT")
    m = bedah.buka(asal / "onnx" / f"{n}.onnx")
    if n == "vector_estimator":
        bedah.arahan_opsional(m)
    if n == "vocoder":
        bedah.vokoder_bersih(m, bedah.buka(asal / "onnx" / "vocoder.asli.onnx"))
    ort.InferenceSession(m.SerializeToString(), o, providers=["CPUExecutionProvider"])

nomor = json.loads((asal / "onnx/unicode_indexer.json").read_text())
(hasil / "huruf.bin").write_bytes(array.array("h", nomor).tobytes())
kenal = lambda c: ord(c) < len(nomor) and nomor[ord(c)] >= 0
with open(hasil / "urai.txt", "w", encoding="utf-8") as f:
    for c in map(chr, range(0xA0, 0x20000)):
        u = unicodedata.normalize("NFKD", c)
        if u != c and not 0xAC00 <= ord(c) <= 0xD7A3 and all(kenal(x) or x == " " for x in u):
            f.write(f"{ord(c):x}\t{u}\n")

for g in sorted((asal / "voice_styles").glob("*.json")):
    x = json.loads(g.read_text())
    def datar(l):
        return [z for y in l for z in datar(y)] if isinstance(l, list) else [l]
    assert x["style_ttl"]["dims"] == [1, 50, 256] and x["style_dp"]["dims"] == [1, 8, 16]
    (hasil / f"{g.stem}.suara").write_bytes(array.array("f", datar(x["style_ttl"]["data"]) + datar(x["style_dp"]["data"])).tobytes())
