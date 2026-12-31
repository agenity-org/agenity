import Core
import ExpoModulesCore
import Network

/// What the Go code says about a no is a sentence for the person already.
private final class Said: Exception, @unchecked Sendable {
  init(_ why: Error?) {
    super.init(name: "ERR_LINE", description: why?.localizedDescription ?? "This did not work.", code: "ERR_LINE")
  }
}

private final class Ear: NSObject, CoreNewsProtocol {
  weak var module: AgenityCoreModule?
  init(_ module: AgenityCoreModule) { self.module = module }
  func state(_ state: String?, why: String?) { module?.sendEvent("state", ["state": state ?? "", "why": why ?? ""]) }
  func event(_ kind: String?, data: String?) { module?.sendEvent("news", ["kind": kind ?? "", "data": data ?? ""]) }
}

/// The door from the screens to mobile/core.
public final class AgenityCoreModule: Module {
  private var phone: CorePhone?
  private let questions = DispatchQueue(label: "org.agenity.questions", attributes: .concurrent)
  private let net = NWPathMonitor()

  public func definition() -> ModuleDefinition {
    Name("AgenityCore")
    Events("state", "news", "net", "ends")

    OnCreate {
      self.net.pathUpdateHandler = { [weak self] path in self?.sendEvent("net", ["online": path.status == .satisfied]) }
      self.net.start(queue: .global(qos: .utility))
      Closed.it.onEnd = { [weak self] in self?.sendEvent("ends", [:]) }
    }
    Function("online") { () -> Bool in self.net.currentPath.status == .satisfied }

    Function("isCode") { (link: String) -> Bool in CoreIsCode(link) }
    // The engine of the screens knows no names of languages.
    Function("languageName") { (code: String, inThe: String) -> String in Locale(identifier: inThe).localizedString(forIdentifier: code) ?? code }
    AsyncFunction("connect") { (link: String, name: String, promise: Promise) in
      questions.async {
        var why: NSError?
        let connection = CoreConnect(link, name, &why)
        if let why { promise.reject(Said(why)) } else { promise.resolve(connection) }
      }
    }
    Function("giveUp") { CoreGiveUp() }
    Function("open") { (connection: String) in
      self.phone?.close()
      var why: NSError?
      self.phone = CoreOpen(connection, Ear(self), &why)
      Closed.it.line = self.phone
      if let why { throw Said(why) }
    }
    // One that waits for the line must not hold up the others.
    AsyncFunction("ask") { (method: String, path: String, body: String, promise: Promise) in
      guard let phone = self.phone else { return promise.reject(Exception(name: "ERR_LINE", description: "This phone is not connected.")) }
      questions.async {
        do {
          let answer = try phone.ask(method, path: path, body: body)
          promise.resolve(["status": answer.status, "text": answer.text()])
        } catch {
          promise.reject(Said(error))
        }
      }
    }
    AsyncFunction("picture") { (path: String, promise: Promise) in
      guard let phone = self.phone else { return promise.reject(Exception(name: "ERR_LINE", description: "This phone is not connected.")) }
      questions.async {
        do {
          let answer = try phone.ask("GET", path: path, body: "")
          promise.resolve(["status": answer.status, "body": (answer.body ?? Data()).base64EncodedString()])
        } catch {
          promise.reject(Said(error))
        }
      }
    }
    AsyncFunction("sound") { (path: String, kind: String, before: String, body: Data, most: Int, promise: Promise) in
      guard let phone = self.phone else { return promise.reject(Exception(name: "ERR_LINE", description: "This phone is not connected.")) }
      questions.async {
        do {
          let answer = try phone.sound(path, kind: kind, before: before, body: body, most: most)
          promise.resolve(["status": answer.status, "body": answer.body ?? Data()])
        } catch {
          promise.reject(Said(error))
        }
      }
    }
    Function("sleep") { (newest: String) in
      self.phone?.sleep()
      DispatchQueue.main.async { Closed.it.toBack(newest) }
    }
    Function("wake") {
      DispatchQueue.main.async { Closed.it.toFront() }
      self.phone?.wake()
    }
    // What calls the person while nobody looks at the app, see Closed.swift.
    AsyncFunction("mayTell") { (promise: Promise) in Closed.may { promise.resolve($0) } }
    Function("tell") { (connection: String, quiet: Bool) in DispatchQueue.main.async { Closed.it.start(connection, quiet: quiet) } }
    Function("tellNoMore") { DispatchQueue.main.async { Closed.it.stop() } }
    Function("count") { (questions: Int) in Closed.it.counts(questions) }
    Function("stays") { (title: String, newest: String) in DispatchQueue.main.async { Closed.it.stays(title, newest: newest) } }
    Function("hears") { (chats: String, partner: String) in DispatchQueue.main.async { Closed.it.hears(chats, partner: partner) } }
    Function("close") { self.phone?.close(); self.phone = nil }
    OnDestroy { self.phone?.close(); self.phone = nil; self.net.cancel() }
  }
}
