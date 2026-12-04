const zpl = document.getElementById("zpl");
const dpmm = document.getElementById("dpmm");
const width = document.getElementById("width");
const height = document.getElementById("height");
const preview = document.getElementById("preview");
const status = document.getElementById("status");
const warnings = document.getElementById("warnings");
const version = document.getElementById("version");

let timer = 0;
let seq = 0;
let objectURL = "";

function query(format) {
  const params = new URLSearchParams();
  params.set("format", format);
  params.set("dpmm", dpmm.value);
  if (width.value !== "") params.set("width", width.value);
  if (height.value !== "") params.set("height", height.value);
  return params;
}

function schedule() {
  window.clearTimeout(timer);
  timer = window.setTimeout(function () {
    renderPreview();
  }, 400);
}

async function renderPreview() {
  const ticket = ++seq;
  status.textContent = "Rendering…";
  const imageParams = query("png");
  const warningParams = query("png");
  warningParams.set("warnings", "json");
  try {
    const [imageRes, warningRes] = await Promise.all([
      fetch("/v1/render?" + imageParams.toString(), {
        method: "POST",
        headers: { "Content-Type": "text/plain; charset=utf-8" },
        body: zpl.value,
      }),
      fetch("/v1/render?" + warningParams.toString(), {
        method: "POST",
        headers: { "Content-Type": "text/plain; charset=utf-8" },
        body: zpl.value,
      }),
    ]);
    if (ticket !== seq) return;
    if (!imageRes.ok) {
      const problem = await imageRes.json().catch(function () {
        return { details: imageRes.statusText };
      });
      preview.removeAttribute("src");
      status.textContent = problem.details || "The label could not be rendered.";
      showWarnings([]);
      return;
    }
    const blob = await imageRes.blob();
    if (ticket !== seq) return;
    if (objectURL) URL.revokeObjectURL(objectURL);
    objectURL = URL.createObjectURL(blob);
    preview.src = objectURL;
    preview.alt = "Rendered ZPL label";
    status.textContent = "";
    if (warningRes.ok) {
      const report = await warningRes.json();
      showWarnings(report.warnings || []);
    } else {
      showWarnings([]);
    }
  } catch (err) {
    if (ticket !== seq) return;
    status.textContent = "The preview request failed.";
  }
}

function showWarnings(items) {
  warnings.replaceChildren();
  if (!items.length) {
    const li = document.createElement("li");
    li.className = "empty";
    li.textContent = "No warnings";
    warnings.appendChild(li);
    return;
  }
  items.forEach(function (item) {
    const li = document.createElement("li");
    const where = item.command ? item.command + " at " + item.position + ": " : "";
    li.textContent = where + (item.message || "warning");
    warnings.appendChild(li);
  });
}

async function download(format) {
  status.textContent = "";
  const params = query(format);
  const res = await fetch("/v1/render?" + params.toString(), {
    method: "POST",
    headers: { "Content-Type": "text/plain; charset=utf-8" },
    body: zpl.value,
  });
  if (!res.ok) {
    const problem = await res.json().catch(function () {
      return { details: res.statusText };
    });
    status.textContent = problem.details || "Download failed.";
    return;
  }
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = format === "pdf" ? "label.pdf" : "label.png";
  document.body.appendChild(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}

zpl.addEventListener("input", schedule);
dpmm.addEventListener("change", schedule);
width.addEventListener("input", schedule);
height.addEventListener("input", schedule);
document.getElementById("download-png").addEventListener("click", function () {
  download("png");
});
document.getElementById("download-pdf").addEventListener("click", function () {
  download("pdf");
});

fetch("/version")
  .then(function (res) { return res.json(); })
  .then(function (body) {
    if (body.version) version.textContent = "v" + body.version;
  })
  .catch(function () {});

renderPreview();
