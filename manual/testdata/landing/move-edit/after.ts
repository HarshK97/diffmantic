function checkout(cart: Cart, coupon?: string) {
  if (coupon) {
    return applyDiscount(cart.subtotal, coupon, "15%");
  }
  const subtotal = sumItems(cart.items);
  const tax = calcTax(subtotal);
  return subtotal + tax;
}
