#![deny(clippy::needless_return)]
pub fn a() -> i32 { return 1; }
pub fn pi() -> f64 { 3.14159 }
pub fn same(a: i32) -> bool { a == a }
