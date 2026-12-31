import BackgroundTasks
import Core
import ExpoModulesCore
import Security
import UIKit
import UserNotifications

/// What calls the person while nobody looks at the app (docs/adr/0038, points 11 to 14). mobile/core/waiting.go works out what
/// a note says; here it is drawn, and answered. No push service carries it. So iOS lets the app wait at the hub only for half a
/// minute after one has left it, and after that lets it look now and then.
///
/// Everything here runs on the main queue. What the Go code says comes from a thread of its own.
final class Closed: NSObject, CoreNotesProtocol, UNUserNotificationCenterDelegate {
  static let it = Closed()

  private static let look = "org.agenity.look" // stands in the Info.plist too
  private static let early: TimeInterval = 15 * 60 // iOS takes no wish for sooner, and mostly comes later
  private static let buttons = 3 // iOS shows four, and the fourth one is for own words
  private static let words = "words", end = "end", talk = "talk", inApp = "app", opensIt = "open"

  /// The line of the screens. While one speaks with the screen off it is open, and the hub knows this phone by one key.
  weak var line: CorePhone?
  /// Somebody has tapped "End" on the note of a conversation.
  var onEnd: () -> Void = {}

  private let notes = UNUserNotificationCenter.current()
  private let kept = UserDefaults(suiteName: "agenity-closed") ?? .standard
  private var waiting: CoreWaiting?
  private var talks = false
  private var looked: (() -> Void)?
  private var time = UIBackgroundTaskIdentifier.invalid // that iOS gives the app after one has left it

  private var on: Bool { kept.bool(forKey: "on") }
  private var quiet: Bool { kept.bool(forKey: "quiet") } // the app is locked, so a note does not show what is behind the lock
  private var shown: String { kept.string(forKey: "shown") ?? "" }

  // ---- What the screens say ----

  /// Before the app has started: iOS may have started it only for an answer, or to look.
  func begins() {
    notes.delegate = self
    BGTaskScheduler.shared.register(forTaskWithIdentifier: Self.look, using: .main) { [self] task in looks(task) }
  }

  static func may(_ then: @escaping (Bool) -> Void) {
    UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound, .badge]) { may, _ in then(may) }
  }

  func start(_ connection: String, quiet: Bool) {
    Safe.set(connection)
    kept.set(true, forKey: "on")
    kept.set(quiet, forKey: "quiet")
  }

  func stop() {
    rests()
    BGTaskScheduler.shared.cancel(taskRequestWithIdentifier: Self.look)
    Safe.forget()
    for key in ["on", "quiet", "shown", "choices"] { kept.removeObject(forKey: key) }
    notes.removeAllDeliveredNotifications()
    counts(0)
  }

  func toFront() {
    rests()
    talks = false
    notes.removeAllDeliveredNotifications() // the person looks at the app now, so they have done their work
  }

  /// One leaves the app. The screens say so too, a moment later.
  func leaves() { if on { holds() } }

  /// newest is when the newest message was written that the person has seen in the list.
  func toBack(_ newest: String) {
    ended()
    guard on else { return }
    keep(CoreSince(shown, newest))
    asksToLook()
    holds()
    listens()
  }

  /// One has left the app and speaks on, with the one of this title.
  func stays(_ title: String, newest: String) {
    talks = true
    holds() // between two sentences there can be a moment without any sound
    if on { keep(CoreSince(shown, newest)) }
    let note = UNMutableNotificationContent()
    note.title = quiet ? "You are speaking with Agenity" : "You are speaking with \(title)"
    note.body = "It hears you, also while the screen is off."
    note.categoryIdentifier = Self.talk
    note.interruptionLevel = .passive
    knows()
    show(note, at: Self.talk)
  }

  /// And that is over.
  func ended() {
    talks = false
    notes.removeDeliveredNotifications(withIdentifiers: [Self.talk])
  }

  /// While one speaks the app has the chats anyway.
  func hears(_ list: String, partner: String) { if on, talks { keep(CoreMeet(shown, list, partner, self)) } }

  // ---- The time that iOS gives ----

  private func holds() {
    guard time == .invalid else { return }
    time = UIApplication.shared.beginBackgroundTask(withName: "agenity") { [self] in rests() }
  }

  private func listens() {
    guard waiting == nil, on, let connection = Safe.get() else { return }
    waiting = CoreListen(connection, shown, self, nil)
  }

  private func rests() {
    waiting?.close()
    waiting = nil
    looked = nil
    if time != .invalid { UIApplication.shared.endBackgroundTask(time); time = .invalid }
  }

  private func asksToLook() {
    let wish = BGAppRefreshTaskRequest(identifier: Self.look)
    wish.earliestBeginDate = Date(timeIntervalSinceNow: Self.early)
    try? BGTaskScheduler.shared.submit(wish) // the person can have switched it off, and a simulator has none
  }

  private func looks(_ task: BGTask) {
    guard on, UIApplication.shared.applicationState == .background, !talks else { return task.setTaskCompleted(success: true) }
    asksToLook()
    var over = false
    let ends = { [self] (well: Bool) in
      if over { return }
      over = true
      rests()
      task.setTaskCompleted(success: well)
    }
    task.expirationHandler = { DispatchQueue.main.async { ends(false) } }
    // A note is on its way to iOS for a moment, and nothing goes on after the end.
    looked = { DispatchQueue.main.asyncAfter(deadline: .now() + 1) { ends(true) } }
    listens()
  }

  // ---- What the Go code says ----

  func works(_: Bool) {}
  func keep(_ shown: String?) {
    kept.set(shown ?? "", forKey: "shown")
    DispatchQueue.main.async { self.looked?() }
  }
  func counts(_ questions: Int) { notes.setBadgeCount(questions) }
  func read(_ place: String?) { if let place { notes.removeDeliveredNotifications(withIdentifiers: [place]) } }
  func over(_ why: String?) {
    DispatchQueue.main.async { [self] in
      stop()
      tells("Agenity", why ?? "", opens: "phone")
    }
  }
  func say(_ note: CoreNote?) {
    guard let note else { return }
    DispatchQueue.main.async { [self] in
      let choices = note.choices.split(separator: "\n").map(String.init), several = note.chat == ""
      let one = UNMutableNotificationContent()
      one.title = note.title
      one.body = !quiet ? note.says(Self.buttons) : several ? "Open the app to read them" : choices.isEmpty && !note.inApp ? "A new message" : "A question for you"
      one.userInfo = ["title": note.title, "opens": note.opens, "chat": note.chat, "question": note.question]
      if note.rings { one.sound = .default } else { one.interruptionLevel = .passive }
      if note.inApp { knows(); one.categoryIdentifier = Self.inApp } else if !quiet, !several { knows(choices); one.categoryIdentifier = name(choices) }
      show(one, at: note.place)
    }
  }

  // ---- The notes ----

  private func tells(_ title: String, _ body: String, opens: String) {
    let note = UNMutableNotificationContent()
    note.title = title
    note.body = body
    note.sound = .default
    note.userInfo = ["opens": opens]
    show(note, at: "told")
  }

  /// A note at a place comes instead of the one before.
  private func show(_ note: UNNotificationContent, at place: String) {
    // iOS takes the kinds of notes on a way of their own. When it answers, it knows them.
    notes.getNotificationCategories { [notes] _ in notes.add(UNNotificationRequest(identifier: place, content: note, trigger: nil)) }
  }

  /// iOS wants to know the buttons before the note, as a kind of notes. So each list of choices is one, and the last ones stay
  /// known: their notes can still be there.
  private func knows(_ choices: [String]? = nil) {
    var all = kept.array(forKey: "choices") as? [[String]] ?? []
    if let choices {
      all = Array((all.filter { $0 != choices } + [choices]).suffix(20))
      kept.set(all, forKey: "choices")
    }
    // It counts as the word of the person, so nobody gives it who only finds the phone.
    let own = UNTextInputNotificationAction(identifier: Self.words, title: "Answer", options: .authenticationRequired, textInputButtonTitle: "Send", textInputPlaceholder: "Your answer")
    let kinds = all.map { choices in
      UNNotificationCategory(identifier: name(choices), actions: choices.prefix(Self.buttons).map { UNNotificationAction(identifier: "say " + $0, title: $0, options: .authenticationRequired) } + [own], intentIdentifiers: [])
    }
    let talk = UNNotificationCategory(identifier: Self.talk, actions: [UNNotificationAction(identifier: Self.end, title: "End")], intentIdentifiers: [])
    // What is answered in the app alone: its one button opens it, as a tap on the note does.
    let inApp = UNNotificationCategory(identifier: Self.inApp, actions: [UNNotificationAction(identifier: Self.opensIt, title: "Open", options: .foreground)], intentIdentifiers: [])
    notes.setNotificationCategories(Set(kinds + [talk, inApp]))
  }
  private func name(_ choices: [String]) -> String { "ask " + choices.joined(separator: "\n") }

  /// While the app is on the screen it shows itself what is new.
  func userNotificationCenter(_: UNUserNotificationCenter, willPresent _: UNNotification, withCompletionHandler done: @escaping (UNNotificationPresentationOptions) -> Void) { done([]) }

  func userNotificationCenter(_: UNUserNotificationCenter, didReceive tap: UNNotificationResponse, withCompletionHandler done: @escaping () -> Void) {
    let about = tap.notification.request.content.userInfo
    func of(_ what: String) -> String { about[what] as? String ?? "" }
    switch tap.actionIdentifier {
    case UNNotificationDefaultActionIdentifier, Self.opensIt:
      if of("opens") != "", let page = URL(string: "agenity://" + of("opens")) { UIApplication.shared.open(page) } // else iOS shows the app as it is
      done()
    case Self.end:
      onEnd()
      done()
    case UNNotificationDismissActionIdentifier:
      done()
    default:
      let text = ((tap as? UNTextInputNotificationResponse)?.userText ?? String(tap.actionIdentifier.dropFirst("say ".count))).trimmingCharacters(in: .whitespacesAndNewlines)
      if text.isEmpty { return done() }
      answers(text, chat: of("chat"), question: of("question"), title: of("title"), opens: of("opens"), done)
    }
  }

  private func answers(_ text: String, chat: String, question: String, title: String, opens: String, _ done: @escaping () -> Void) {
    holds()
    let line = talks ? self.line : nil
    if line == nil { listens() } // it also looks what is still open after it
    let waiting = self.waiting
    DispatchQueue.global(qos: .userInitiated).async { [self] in
      var no: String?
      do {
        if let line { try line.answer(chat, question: question, text: text) } else if let waiting { try waiting.answer(chat, question: question, text: text) } else { no = "This phone is not connected." }
      } catch { no = error.localizedDescription }
      DispatchQueue.main.async { [self] in
        if let no { tells("Not sent: “\(text)”", "\(title). \(no) Tap to answer in the app.", opens: opens) }
        done()
      }
    }
  }
}

/// The key of this phone, once more: the one of the screens cannot be read while the phone is locked. Only this phone has it,
/// and nobody before it was unlocked once.
private enum Safe {
  private static let place: [String: Any] = [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: "agenity-closed", kSecAttrAccount as String: "connection"]

  static func set(_ text: String) {
    forget()
    let what: [String: Any] = [kSecValueData as String: Data(text.utf8), kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly]
    SecItemAdd(place.merging(what) { $1 } as CFDictionary, nil)
  }
  static func get() -> String? {
    var found: CFTypeRef?
    guard SecItemCopyMatching(place.merging([kSecReturnData as String: true]) { $1 } as CFDictionary, &found) == errSecSuccess, let data = found as? Data else { return nil }
    return String(data: data, encoding: .utf8)
  }
  static func forget() { SecItemDelete(place as CFDictionary) }
}

/// What has to be there before the screens are.
public final class AgenityAppDelegate: ExpoAppDelegateSubscriber {
  public func application(_: UIApplication, didFinishLaunchingWithOptions _: [UIApplication.LaunchOptionsKey: Any]? = nil) -> Bool {
    Closed.it.begins()
    return true
  }
  public func applicationDidEnterBackground(_: UIApplication) { Closed.it.leaves() }
}
