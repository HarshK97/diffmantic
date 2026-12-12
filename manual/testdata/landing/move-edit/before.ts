function checkout(cart: Cart, coupon?: string) {
  const subtotal = sumItems(cart.items);
  const tax = calcTax(subtotal);
  if (coupon) {
    return applyDiscount(subtotal, coupon, "10%");
  }
  return subtotal + tax;
}
