import MonacoAPI
import MonacoCore
import PhotosUI
import SwiftUI

struct FirstRunFace: View {
    @Environment(AppEnvironment.self) private var environment
    @Environment(AppSessionStore.self) private var session
    @Environment(ToastCenter.self) private var toasts

    private static let size: CGFloat = 112

    @State private var showsFaces = false
    @State private var uploads = ProfilePhotoUploadGate()
    @State private var submission = IdempotentSubmission()

    var body: some View {
        VStack(spacing: MonacoTheme.Space.sm) {
            MonacoAvatar(
                photoURL: session.profile?.photoURL?.absoluteString,
                displayName: session.profile?.displayName ?? "", size: Self.size, seed: session.profile?.userID
            )
            .overlay {
                if uploads.isUploading {
                    Circle().fill(MonacoTheme.canvas.opacity(0.6))
                    ProgressView().tint(MonacoTheme.ink)
                }
            }
            .accessibilityHidden(true)
            Button(OnboardingCopy.changeFace) { showsFaces = true }
                .buttonStyle(.monacoCompact)
                .disabled(uploads.isUploading)
                .accessibilityLabel("Change your face")
                .accessibilityIdentifier("onboarding-photo")
        }
        .frame(maxWidth: .infinity)
        .padding(.bottom, MonacoTheme.Space.s)
        .sheet(isPresented: $showsFaces) {
            FacePickerSheet(
                currentCharacter: nil,
                onPickCharacter: { character in
                    showsFaces = false
                    Task { await wear(character) }
                },
                onPickPhoto: { item in
                    showsFaces = false
                    Task { await upload(item) }
                })
        }
    }

    private func wear(_ character: MonacoCharacter) async {
        await uploads.run {
            guard let data = UIImage(named: character.imageName)?.pngData() else {
                toasts.current = MonacoToast(message: "That face is missing. Try another.")
                return
            }
            await save(data)
        }
    }

    private func upload(_ item: PhotosPickerItem) async {
        await uploads.run {
            guard let data = try? await item.loadTransferable(type: Data.self) else {
                toasts.current = MonacoToast(message: "Couldn't read that photo.")
                return
            }
            switch await ProfilePhotoUploadPreparer.prepared(from: data) {
            case .success(let ready): await save(ready.data)
            case .failure(let failure): toasts.current = MonacoToast(message: failure.memberMessage)
            }
        }
    }

    private func save(_ data: Data) async {
        if case .failed(let message) = await session.saveProfilePhoto(
            data, auth: environment.auth, submission: submission)
        {
            toasts.current = MonacoToast(message: message)
        }
        submission = IdempotentSubmission()
    }
}
