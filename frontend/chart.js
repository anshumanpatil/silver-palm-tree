  const positions = [
    { planet: [200, 96], sign: [200, 182] },
    { planet: [100, 37], sign: [96, 84] },
    { planet: [37, 100], sign: [84, 98] },
    { planet: [100, 200], sign: [182, 200] },
    { planet: [37, 300], sign: [84, 302] },
    { planet: [100, 363], sign: [96, 316] },
    { planet: [200, 304], sign: [200, 218] },
    { planet: [300, 363], sign: [304, 316] },
    { planet: [363, 300], sign: [316, 302] },
    { planet: [300, 200], sign: [218, 200] },
    { planet: [363, 100], sign: [316, 98] },
    { planet: [300, 37], sign: [304, 84] },
  ];
  const planetOrder = ["Su", "Mo", "Ma", "Me", "Ju", "Ve", "Sa", "Ra", "Ke"];
  const colors = {
    Su: "#e52f40", Mo: "#7971c9", Ma: "#388048", Me: "#4168a5",
    Ju: "#a346ac", Ve: "#39835b", Sa: "#bd3526", Ra: "#ba2e26", Ke: "#ae8040",
  };

  function signNumber(value, description) {
    if (!Number.isInteger(value) || value < 1 || value > 12) {
      throw new Error(`${description} must have a rashi from 1 to 12`);
    }
    return value;
  }

  function chartData(chart) {
    if (!chart || typeof chart !== "object" || !chart.lagna || !chart.lagna.Lg ||
        !chart.graha || typeof chart.graha !== "object" || Array.isArray(chart.graha)) {
      throw new Error("Full chart response must include lagna.Lg and graha");
    }
    const ascendant = signNumber(chart.lagna.Lg.rashi, "Ascendant");
    const houses = positions.map((_, index) => ({
      sign: (ascendant + index - 1) % 12 + 1,
      planets: [],
    }));
    for (const planet of planetOrder) {
      if (!Object.hasOwn(chart.graha, planet)) {
        throw new Error(`Full chart response is missing ${planet}`);
      }
      const point = chart.graha[planet];
      const sign = signNumber(point && point.rashi, planet);
      houses[(sign - ascendant + 12) % 12].planets.push(planet);
    }
    return houses;
  }

  function render(container, chart, SVG) {
    const houses = chartData(chart);
    const draw = SVG().addTo(container).viewbox(0, 0, 400, 400)
      .attr({ role: "img", "aria-label": houses.map((house, index) =>
        `House ${index + 1}, sign ${house.sign}: ${house.planets.join(", ") || "no planets"}`
      ).join("; ") });
    const lines = draw.group().fill("none").stroke({ color: "#ed8b40", width: 1.4 });
    lines.rect(398, 398).move(1, 1);
    lines.line(0, 0, 400, 400);
    lines.line(400, 0, 0, 400);
    lines.polygon("200,0 400,200 200,400 0,200");

    houses.forEach((house, index) => {
      const position = positions[index];
      draw.text(String(house.sign)).font({ family: "Arial, sans-serif", size: 13, weight: 700 })
        .fill("#c43b32").center(...position.sign);
      const rows = Math.ceil(house.planets.length / 3);
      house.planets.forEach((planet, planetIndex) => {
        const row = Math.floor(planetIndex / 3);
        const rowLength = Math.min(3, house.planets.length - row * 3);
        const x = position.planet[0] + (planetIndex % 3 - (rowLength - 1) / 2) * 24;
        const y = position.planet[1] + (row - (rows - 1) / 2) * 18;
        draw.text(planet).font({ family: "Arial, sans-serif", size: 15, weight: 700 })
          .fill(colors[planet]).center(x, y);
      });
    });
  }

export { chartData, render };
