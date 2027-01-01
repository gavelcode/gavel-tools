pub fn k1(a: Option<i32>) -> i32 { if a.is_some() { return a.unwrap(); } return 1; }
#[cfg(test)]
mod tests {
    #[test]
    fn t() { let v: Vec<i32> = Vec::new(); assert!(v.len() == 0); }
}
