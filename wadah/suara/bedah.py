"""Mengubah hitungan di dalam model Supertonic 3 supaya lebih ringan. Dipakai siapkan.py."""
import numpy as np
from google.protobuf import descriptor_pb2 as d, descriptor_pool, message_factory

# Pembaca ONNX kecil: hanya bidang yang dibutuhkan yang disebut, sisanya ikut tersimpan utuh.
f=d.FileDescriptorProto(name='o.proto',package='onnx',syntax='proto2'); T=d.FieldDescriptorProto
def M(n,*fs):
    m=f.message_type.add(name=n)
    for nm,no,ty,rep in fs:
        x=m.field.add(name=nm,number=no,label=3 if rep else 1)
        if isinstance(ty,str): x.type=11; x.type_name='.onnx.'+ty
        else: x.type=ty
        if rep and ty in(1,2,3,5): x.options.packed=(n=='TensorProto')
B,St,I,F,I3=12,9,3,2,5
M('TensorProto',('dims',1,I,1),('data_type',2,I3,0),('float_data',4,F,1),('int32_data',5,I3,1),('int64_data',7,I,1),('name',8,St,0),('raw_data',9,B,0))
M('AttributeProto',('name',1,St,0),('f',2,F,0),('i',3,I,0),('s',4,B,0),('t',5,'TensorProto',0),('floats',7,F,1),('ints',8,I,1),('type',20,I3,0))
M('NodeProto',('input',1,St,1),('output',2,St,1),('name',3,St,0),('op_type',4,St,0),('attribute',5,'AttributeProto',1),('domain',7,St,0))
M('Dim',('dim_value',1,I,0),('dim_param',2,St,0)); M('Shape',('dim',1,'Dim',1)); M('TT',('elem_type',1,I3,0),('shape',2,'Shape',0)); M('TypeProto',('tensor_type',1,'TT',0))
M('ValueInfoProto',('name',1,St,0),('type',2,'TypeProto',0))
M('GraphProto',('node',1,'NodeProto',1),('name',2,St,0),('initializer',5,'TensorProto',1),('input',11,'ValueInfoProto',1),('output',12,'ValueInfoProto',1),('value_info',13,'ValueInfoProto',1))
M('ModelProto',('graph',7,'GraphProto',0))
p=descriptor_pool.DescriptorPool(); p.Add(f); C=lambda n:message_factory.GetMessageClass(p.FindMessageTypeByName('onnx.'+n))
Model,Node,Value,Tensor,Attr=map(C,('ModelProto','NodeProto','ValueInfoProto','TensorProto','AttributeProto'))


def buka(berkas):
    m = Model()
    m.ParseFromString(berkas.read_bytes())
    return m


def isi_baru(g, nama, jenis, isi, dim=()):
    t = g.initializer.add(name=nama, data_type=jenis, raw_data=isi.tobytes())
    t.dims.extend(dim)


def arahan_opsional(m):
    """Penebak menghitung dua versi sekaligus, dengan dan tanpa arahan teks, lalu menggabungnya.

    Sesudah ini, masukan "salinan" memilih 2 atau 1 versi, dan keluarannya kecepatan mentah yang digabung di mesin.c.
    Arahan hanya berguna di langkah-langkah pertama, jadi langkah sisanya cukup setengah hitungan.
    """
    g, p = m.graph, "/vector_estimator/"
    akhir = p + "vector_field/proj_out/Mul_output_0"
    ganda = {p + x + "_output_0" for x in ("Tile_1", "Tile_2", "Tile_3", "Tile_4", "Concat_5", "Concat_6", "Concat_7")}
    isi_baru(g, "sumbu_0", 7, np.array([0], "i8"), (1,))
    urut, ketemu = [], set()
    for n in g.node:
        urut.append(n)
        for i, k in enumerate(n.output):
            if k in ganda:
                ketemu.add(k)
                n.output[i] = k + "_dua"
                urut.append(Node(op_type="Slice", name=k + "_iris", input=[k + "_dua", "sumbu_0", "salinan", "sumbu_0"], output=[k]))
            elif k == akhir:
                n.output[i] = "kecepatan"
    assert ketemu == ganda, ganda - ketemu
    perlu, simpan = {"kecepatan"}, []
    for n in reversed(urut):  # penggabungan yang lama tidak dipakai lagi
        if any(k in perlu for k in n.output):
            perlu.update(n.input)
            simpan.append(Node.FromString(n.SerializeToString()))
    del g.node[:], g.output[:]
    g.node.extend(reversed(simpan))
    g.input.add(name="salinan").type.tensor_type.elem_type = 7
    g.input[-1].type.tensor_type.shape.dim.add(dim_value=1)
    g.output.add(name="kecepatan").type.tensor_type.elem_type = 1
    for _ in range(3):
        g.output[-1].type.tensor_type.shape.dim.add()


def vokoder_bersih(m, asli):
    """Vokoder int8 mendesis di jeda antar kata, terutama karena lapisan pertamanya terlalu dibulatkan.

    Blok 0 sampai 7 tetap int8, karena di sanalah hitungannya paling berat. Lapisan pertama, dua blok terakhir, dan
    kepalanya memakai bobot dari vokoder asli. Noise di jeda turun dari +16 dB menjadi +1 dB dibanding vokoder asli.
    """
    g = m.graph
    bobot = {t.name: t for t in asli.graph.initializer}
    conv = {n.name: n for n in asli.graph.node if n.op_type == "Conv"}
    ganti = [n for n in g.node if n.op_type == "Conv" and not any(f"/convnext.{i}/" in n.name for i in range(8))]
    assert len(ganti) == 9, len(ganti)
    for n in ganti:
        for i, x in enumerate(conv[n.name].input[1:], 1):
            n.input[i] = "asli_" + x
            g.initializer.add().CopyFrom(bobot[x])
            g.initializer[-1].name = n.input[i]
    # Angka yang masuk dan keluar dari lapisan pertama juga tidak dibulatkan.
    q = {n.output[0]: n.input[0] for n in g.node if n.op_type == "QuantizeLinear"}
    dq = {n.output[0]: q[n.input[0]] for n in g.node if n.op_type == "DequantizeLinear" and n.input[0] in q}
    awal = {"/decoder/embed/net/Conv", "/decoder/convnext.0/dwconv/Pad", "/decoder/convnext.0/Add"}
    for n in g.node:
        if n.name in awal:
            awal.remove(n.name)
            for i, x in enumerate(n.input):
                if x in dq and (i == 0 or n.op_type != "Add"):
                    n.input[i] = dq[x]
    assert not awal, awal
    perlu, simpan = {o.name for o in g.output}, []
    for n in reversed(g.node):
        if any(k in perlu for k in n.output):
            perlu.update(n.input)
            simpan.append(Node.FromString(n.SerializeToString()))
    pakai = [type(t).FromString(t.SerializeToString()) for t in g.initializer if t.name in perlu]
    del g.node[:], g.initializer[:]
    g.node.extend(reversed(simpan))
    g.initializer.extend(pakai)
