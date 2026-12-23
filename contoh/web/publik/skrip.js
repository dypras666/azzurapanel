const jam = document.getElementById("jam");
const { waktu } = await (await fetch("/api/waktu")).json();
jam.dateTime = waktu;
jam.textContent = new Date(waktu).toLocaleString("id-ID");
