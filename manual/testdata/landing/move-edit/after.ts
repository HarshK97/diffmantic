function discount(n: number, pct: number) {
  return Math.round(n * (1 - pct / 100));
}

function price(cents: number, sym = "$") {
  return sym + (cents / 100).toFixed(2);
}
