pub mod infrastructure { pub fn x() {} }
pub fn f() { infrastructure::x(); self::infrastructure::x(); }
