# 0007 Discount for large orders

Orders of 100.00 or more get a 10% discount. The order's own line and the total both show the discounted amount. The discount applies to each order on its own.

## Approach

Decided with the maintainer: put the discount rule in its own small function with a test, call it from the existing loop, and leave the rest of `main.go` as it is. Restructuring `main.go` was considered and turned down for this ticket.
