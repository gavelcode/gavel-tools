use crate as root;
pub fn f() { root::infrastructure::db::connect(); }
