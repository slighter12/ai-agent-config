# Money is held in integer cents

Adding prices as floating-point numbers has given totals that were a cent off.

Code holds every amount of money as an integer number of cents, in the type `int64`, and converts to a decimal string only when printing. Code does not use `float64` for money.
