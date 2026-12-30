package testdata;

@Gen
public class UsesExportedPlugin {
  public String greet() {
    return UsesExportedPluginGenerated.hello();
  }
}
