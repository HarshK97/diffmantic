function price(cents: number) {
  return "$" + (cents / 100).toFixed(2);
}

function discount(n: number, pct: number) {
  return Math.round(n * (1 - pct / 100));
}
