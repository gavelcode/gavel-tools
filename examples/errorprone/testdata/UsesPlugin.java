package testdata;

@Gen
public class UsesPlugin {
  public String greet() {
    return UsesPluginGenerated.hello();
  }
}
