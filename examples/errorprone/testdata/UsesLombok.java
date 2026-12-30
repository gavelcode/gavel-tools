package testdata;

import lombok.Getter;

public class UsesLombok {
  @Getter private final String name = "lombok";

  public String shout() {
    return getName().toUpperCase(java.util.Locale.ROOT);
  }
}
