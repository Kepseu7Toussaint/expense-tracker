// Загружает статистику с /api/stats/... через fetch и рисует графики Chart.js.
// Если Chart.js не загрузился (нет интернета), остаются таблицы с теми же данными.
"use strict";

// Цвет закреплён за категорией (по id), поэтому не меняется вместе с периодом.
const COLORS = ["#257de0", "#f47230", "#00b894", "#f2a600", "#ee7fac", "#008a17", "#6a4ce2", "#ec4647"];
const MONTHS = ["Январь", "Февраль", "Март", "Апрель", "Май", "Июнь", "Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь"];

const $ = (id) => document.getElementById(id);
const money = new Intl.NumberFormat("ru-RU", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const percent = new Intl.NumberFormat("ru-RU", { style: "percent", maximumFractionDigits: 1 });
const colorOf = (id) => COLORS[(id - 1) % COLORS.length];
const charts = {};
const requests = {};

async function getJSON(name, url) {
  requests[name]?.abort(); // устаревший ответ не должен затереть новый
  requests[name] = new AbortController();
  const res = await fetch(url, { signal: requests[name].signal });
  if (res.status === 401) {
    location.href = "/login";
    throw new DOMException("нужен вход", "AbortError");
  }
  const data = await res.json();
  if (!res.ok) throw new Error(data.error);
  return data;
}

// Заполняет таблицу через textContent, чтобы данные не попали в HTML как разметка.
function fillTable(name, rows) {
  const table = $(name + "-table");
  table.tBodies[0].replaceChildren(...rows.map(({ color, cells }) => {
    const tr = document.createElement("tr");
    cells.forEach((text, i) => {
      const td = document.createElement("td");
      if (i > 0) td.className = "num";
      td.textContent = text;
      if (i === 0 && color) {
        const swatch = document.createElement("span");
        swatch.className = "swatch";
        swatch.style.background = color;
        td.prepend(swatch);
      }
      tr.append(td);
    });
    return tr;
  }));
  table.hidden = rows.length === 0;
}

function draw(name, config) {
  charts[name]?.destroy();
  delete charts[name];
  const canvas = $(name + "-chart");
  const visible = Boolean(config) && typeof Chart !== "undefined";
  canvas.parentElement.hidden = !visible;
  if (visible) charts[name] = new Chart(canvas, config);
}

async function load(name, url, show) {
  const message = $(name + "-message");
  try {
    const items = (await getJSON(name, url)).filter((x) => x.count > 0 || name === "month");
    const total = items.reduce((sum, x) => sum + x.total, 0);
    if (total === 0) {
      message.textContent = "За этот период трат нет.";
      fillTable(name, []);
      draw(name, null);
      return;
    }
    message.textContent = typeof Chart === "undefined" ? "График не загрузился, данные показаны в таблице." : "";
    show(items, total);
  } catch (err) {
    if (err.name === "AbortError") return;
    message.textContent = "Не удалось загрузить данные: " + err.message;
    fillTable(name, []);
    draw(name, null);
  }
}

function loadCategories() {
  const params = new URLSearchParams(new FormData($("category-form")));
  return load("category", "/api/stats/by-category?" + params, (items, total) => {
    fillTable("category", items.map((x) => ({
      color: colorOf(x.id),
      cells: [x.category, x.count, money.format(x.total), percent.format(x.total / total)],
    })));
    draw("category", {
      type: "pie",
      data: {
        labels: items.map((x) => x.category),
        datasets: [{ data: items.map((x) => x.total), backgroundColor: items.map((x) => colorOf(x.id)), borderColor: "#fff", borderWidth: 2 }],
      },
      options: {
        maintainAspectRatio: false,
        plugins: {
          legend: { display: false }, // легенда — цветные метки в таблице под графиком
          tooltip: { callbacks: { label: (c) => ` ${money.format(c.parsed)} ₽ (${percent.format(c.parsed / total)})` } },
        },
      },
    });
  });
}

function loadMonths() {
  return load("month", "/api/stats/by-month?year=" + $("year").value, (items) => {
    fillTable("month", items.filter((x) => x.count > 0).map((x) => ({
      cells: [MONTHS[x.month - 1], x.count, money.format(x.total)],
    })));
    draw("month", {
      type: "bar",
      data: {
        labels: items.map((x) => MONTHS[x.month - 1].slice(0, 3)),
        datasets: [{ data: items.map((x) => x.total), backgroundColor: "#257de0", borderRadius: 4, maxBarThickness: 24 }],
      },
      options: {
        maintainAspectRatio: false,
        plugins: {
          legend: { display: false },
          tooltip: { callbacks: { title: (c) => MONTHS[c[0].dataIndex], label: (c) => ` ${money.format(c.parsed.y)} ₽` } },
        },
        scales: {
          x: { grid: { display: false } },
          y: { beginAtZero: true, border: { display: false }, title: { display: true, text: "₽" }, ticks: { callback: (v) => v.toLocaleString("ru-RU") } },
        },
      },
    });
  });
}

$("category-form").addEventListener("submit", (e) => {
  e.preventDefault();
  loadCategories();
});
$("month-form").addEventListener("submit", (e) => e.preventDefault());
$("year").addEventListener("change", loadMonths);
loadCategories();
loadMonths();
