const state = {
  buildings: [],
};

const buildingForm = document.querySelector("#building-form");
const apartmentForm = document.querySelector("#apartment-form");
const buildingList = document.querySelector("#building-list");
const buildingSelect = apartmentForm.elements.building_id;
const buildingFilter = document.querySelector("#building-filter");
const message = document.querySelector("#message");

document.querySelector("#refresh").addEventListener("click", loadData);
buildingForm.addEventListener("submit", saveBuilding);
apartmentForm.addEventListener("submit", saveApartment);
buildingFilter.addEventListener("change", render);

loadData();

async function loadData() {
  try {
    state.buildings = await request("/buildings?include=apartments");
    render();
    showMessage("Data loaded.");
  } catch (error) {
    showMessage(error.message, true);
  }
}

async function saveBuilding(event) {
  event.preventDefault();
  const data = Object.fromEntries(new FormData(buildingForm));
  try {
    await request("/buildings", {
      method: "POST",
      body: JSON.stringify(data),
    });
    buildingForm.reset();
    await loadData();
    showMessage("Building saved.");
  } catch (error) {
    showMessage(error.message, true);
  }
}

async function saveApartment(event) {
  event.preventDefault();
  const data = Object.fromEntries(new FormData(apartmentForm));
  data.building_id = Number(data.building_id);
  data.floor = Number(data.floor);
  data.sq_meters = Number(data.sq_meters);

  try {
    await request("/apartments", {
      method: "POST",
      body: JSON.stringify(data),
    });
    apartmentForm.reset();
    apartmentForm.elements.floor.value = 1;
    apartmentForm.elements.sq_meters.value = 50;
    await loadData();
    showMessage("Apartment saved.");
  } catch (error) {
    showMessage(error.message, true);
  }
}

async function deleteBuilding(id) {
  if (!confirm("Delete this building and all its apartments?")) return;
  try {
    await request(`/buildings/${id}`, { method: "DELETE" });
    await loadData();
    showMessage("Building deleted.");
  } catch (error) {
    showMessage(error.message, true);
  }
}

async function deleteApartment(id) {
  try {
    await request(`/apartments/${id}`, { method: "DELETE" });
    await loadData();
    showMessage("Apartment deleted.");
  } catch (error) {
    showMessage(error.message, true);
  }
}

function render() {
  renderBuildingOptions();
  renderCards();
}

function renderBuildingOptions() {
  const previousSelect = buildingSelect.value;
  const previousFilter = buildingFilter.value;

  buildingSelect.innerHTML = state.buildings
    .map((building) => `<option value="${building.id}">${escapeHtml(building.name)}</option>`)
    .join("");

  buildingFilter.innerHTML = `<option value="">All buildings</option>${state.buildings
    .map((building) => `<option value="${building.id}">${escapeHtml(building.name)}</option>`)
    .join("")}`;

  if (previousSelect) buildingSelect.value = previousSelect;
  if (previousFilter) buildingFilter.value = previousFilter;
}

function renderCards() {
  const selectedID = Number(buildingFilter.value);
  const buildings = selectedID
    ? state.buildings.filter((building) => building.id === selectedID)
    : state.buildings;

  if (!buildings.length) {
    buildingList.innerHTML = `<div class="empty">No buildings yet. Add one above to start.</div>`;
    return;
  }

  buildingList.innerHTML = buildings
    .map((building) => {
      const apartments = building.apartments || [];
      return `
        <article class="card">
          <div class="card-header">
            <div>
              <h2>${escapeHtml(building.name)}</h2>
              <p class="address">${escapeHtml(building.address)}</p>
            </div>
            <button class="delete" type="button" onclick="deleteBuilding(${building.id})">Delete</button>
          </div>
          <div class="apartments">
            ${
              apartments.length
                ? apartments.map(renderApartment).join("")
                : `<p class="address">No apartments registered.</p>`
            }
          </div>
        </article>`;
    })
    .join("");
}

function renderApartment(apartment) {
  return `
    <div class="apartment">
      <span>${escapeHtml(apartment.number)} | floor ${apartment.floor} | ${apartment.sq_meters} sq m</span>
      <button class="delete" type="button" onclick="deleteApartment(${apartment.id})">Delete</button>
    </div>`;
}

async function request(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });

  if (response.status === 204) return null;

  const text = await response.text();
  const data = text ? JSON.parse(text) : null;
  if (!response.ok) {
    throw new Error(data?.error || data?.message || response.statusText);
  }
  return data;
}

function showMessage(text, isError = false) {
  message.textContent = text;
  message.classList.toggle("error", isError);
  message.hidden = false;
  clearTimeout(showMessage.timer);
  showMessage.timer = setTimeout(() => {
    message.hidden = true;
  }, 3000);
}

function escapeHtml(value) {
  return String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}
