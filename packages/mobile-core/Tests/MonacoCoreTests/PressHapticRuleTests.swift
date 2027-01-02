import Testing

struct PressHapticRuleTests {
    @Test
    func flagsASilentSystemStyle() {
        let source = """
            Button("Open") { open() }
                .buttonStyle(.plain)
            Button("Close") { close() }
                .buttonStyle(BorderlessButtonStyle())
            """
        #expect(PressHapticRule.violations(in: source) == [2, 4])
    }

    @Test
    func flagsACustomStyleWithoutThePressHaptic() {
        let source = """
            private struct TileStyle: ButtonStyle {
                func makeBody(configuration: Configuration) -> some View {
                    configuration.label.opacity(configuration.isPressed ? 0.8 : 1)
                }
            }
            """
        #expect(PressHapticRule.violations(in: source) == [1])
    }

    @Test
    func passesACustomStyleThatPlaysIt() {
        let source = """
            private struct TileStyle: ButtonStyle {
                func makeBody(configuration: Configuration) -> some View {
                    configuration.label.monacoPressFeedback(configuration.isPressed)
                }
            }
            """
        #expect(PressHapticRule.violations(in: source).isEmpty)
    }

    @Test
    func flagsASelectStyleWhoseFileNeverPlaysSelection() {
        let source = """
            Button { pick(tab) } label: { Text(tab.title) }
                .buttonStyle(.monacoSelect)
            """
        #expect(PressHapticRule.violations(in: source) == [2])
        #expect(PressHapticRule.violations(in: "Haptics.selection()\n" + source).isEmpty)
    }
}
