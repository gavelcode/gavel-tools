#![deny(
    clippy::needless_return,
    clippy::len_zero,
)]

pub fn a() -> i32 {
    return 1;
}

#[cfg(test)]
mod tests {
    #[test]
    fn t() {
        let v: Vec<i32> = Vec::new();
        assert!(v.len() == 0);
    }
}
