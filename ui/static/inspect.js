"use strict";
// Shows the points of the defect before it is recorded and offers the usual
// sizes as buttons. The server works out the points again.
const form = document.getElementById("defect");
if (form) {
  const limits = ["len1", "len2", "len3", "hole"].map((k) => Number(form.dataset[k]));
  const size = form.elements.size;
  const until = form.elements.until;
  const quick = document.getElementById("quick");
  const score = document.getElementById("score");
  const chosen = () => form.querySelector("input[name=type_id]:checked");
  const isHole = () => Boolean(chosen()) && chosen().dataset.hole === "true";

  const points = () => {
    if (until.value) return "4";
    if (!size.value || !chosen()) return "";
    const mm = Number(size.value);
    if (isHole()) return mm <= limits[3] ? "2" : "4";
    return String(1 + limits.slice(0, 3).filter((limit) => mm > limit).length);
  };
  const show = () => {
    const p = points();
    const unit = until.value ? " points per " + form.dataset.step : p === "1" ? " point" : " points";
    score.textContent = p ? "(" + p + unit + ")" : "";
  };
  const button = (text, mm) => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "small ghost";
    b.textContent = text;
    b.addEventListener("click", () => {
      size.value = mm;
      show();
    });
    quick.append(b);
  };
  const offer = () => {
    quick.replaceChildren();
    if (isHole()) {
      button("up to " + limits[3] + " mm", limits[3]);
      button("larger", limits[3] + 1);
    } else {
      limits.slice(0, 3).forEach((limit) => button("up to " + limit + " mm", limit));
      button("longer", limits[2] + 1);
    }
    quick.hidden = false;
    show();
  };
  form.addEventListener("change", (event) => {
    if (event.target.name === "type_id") offer();
  });
  form.addEventListener("input", show);
  offer();
}
