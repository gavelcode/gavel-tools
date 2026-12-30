package testdata;

@Gen
public class UsesPluginWithFinding {
  public boolean same(String other) {
    return UsesPluginWithFindingGenerated.hello() == other;
  }
}
