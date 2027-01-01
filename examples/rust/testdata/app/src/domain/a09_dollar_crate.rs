macro_rules! go { () => { $crate::infrastructure::db::connect() } }
pub fn f() { go!(); }
