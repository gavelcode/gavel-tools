use proc_macro::TokenStream;

#[proc_macro_attribute]
pub fn thing(_attribute: TokenStream, item: TokenStream) -> TokenStream {
    return item;
}
