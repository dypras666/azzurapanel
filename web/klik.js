// Browser layar HDMI (cog 0.18 dengan WPE WebKit 2.48 di Debian 13) melaporkan lepas tombol kiri mouse sebagai
// `auxclick`, bukan `click`, jadi tombol dan tautan tidak bereaksi. Di sini kejadian itu dijadikan klik biasa.
// Browser lain tidak pernah mengirim `auxclick` untuk tombol kiri, jadi di sana berkas ini tidak berbuat apa-apa.
addEventListener('auxclick', (e) => {
  if (!e.isTrusted || e.button !== 0) return;
  e.preventDefault();
  if (typeof e.target.click === 'function') e.target.click();
  else e.target.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, view: window, clientX: e.clientX, clientY: e.clientY }));
}, true);
