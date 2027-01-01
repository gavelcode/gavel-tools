use proc_macro::TokenStream;
#[proc_macro]
pub fn p(i: TokenStream) -> TokenStream { return i; }
