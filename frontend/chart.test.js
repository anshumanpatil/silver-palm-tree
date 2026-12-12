import test from "node:test";
import assert from "node:assert/strict";
import { chartData } from "./chart.js";

function chart(ascendant, signs) {
  const names = ["Su", "Mo", "Ma", "Me", "Ju", "Ve", "Sa", "Ra", "Ke"];
  return {
    lagna: { Lg: { rashi: ascendant } },
    graha: Object.fromEntries(names.map((name, index) => [name, { rashi: signs[index] }])),
  };
}

test("places planets relative to the ascendant and wraps zodiac signs", () => {
  const houses = chartData(chart(11, [11, 12, 1, 2, 3, 4, 5, 6, 10]));
  assert.deepEqual(houses.map((house) => house.sign), [11, 12, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10]);
  assert.deepEqual(houses.map((house) => house.planets), [
    ["Su"], ["Mo"], ["Ma"], ["Me"], ["Ju"], ["Ve"], ["Sa"], ["Ra"], [], [], [], ["Ke"],
  ]);
});

test("keeps all planets when they share one sign", () => {
  const houses = chartData(chart(1, Array(9).fill(1)));
  assert.deepEqual(houses[0].planets, ["Su", "Mo", "Ma", "Me", "Ju", "Ve", "Sa", "Ra", "Ke"]);
});

test("rejects incomplete or invalid chart data", () => {
  assert.throws(() => chartData({}), /lagna.Lg and graha/);
  assert.throws(() => chartData(chart(0, Array(9).fill(1))), /Ascendant.*rashi/);
  assert.throws(() => chartData(chart(1, [13, ...Array(8).fill(1)])), /Su.*rashi/);
  const missing = chart(1, Array(9).fill(1));
  delete missing.graha.Ke;
  assert.throws(() => chartData(missing), /missing Ke/);
});
