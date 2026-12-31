package credential

import "testing"

// Each of these three sets was written before the rules were tried on it, to see how the rules do with sentences that
// nobody had in mind. What they missed at first stands in docs/adr/0042. After that the rules were made better by them.
var alsoGives = []string{
	"By the way, the till password changed, it's sunflower now.", "We changed the password to sunflower.", "The admin password got reset to sunflower yesterday.", "You can sign in with ada / sunflower, that's the password.",
	"The shop's password: starts with sun and ends with flower", "For the test account take the password sunflower", "Set the password to sunflower", "The password should be sunflower everywhere.", "password sunflower",
	"The password reads sunflower.", "Passcode 0815", "PIN: 0815", "pin 0815", "The code word is sunflower", "The door code: 0815", "The door code is 0815.", "The alarm goes off, its PIN is 0815.", "My Netflix password is sunflower and my PIN is 0815.",
	"The password for ada is the word sunflower.", "It is sunflower, the password.", "My pw is sunflower", "The pass for the wifi is sunflower", "The secret key is sunflower", "The combination of the safe is 12-34-56",
	"The password of the database is Sommer2026!", "The root password is toor", "The default password is admin", "The password is password", "The password is secret", "The password is 123456", "The password equals sunflower",
	"the password was changed from rose to sunflower", "Please remember my password: sunflower", "Note my password sunflower for later", "My password never changes: sunflower", "The password (it is sunflower) is on the wall.",
	"The access key ID is AKIAABCDEFGHIJKLMNOP", "Bearer eyJhbGciOiJIUzI1NiJ9", "The licence key is ABCD-1234-EFGH", "Licence key ABCD-EFGH-IJKL", "The backup codes are 1234 5678 and 9012 3456",

	"Unser WLAN-Kennwort heißt Sonnenblume.", "Das Passwort lautet: Sonnenblume", "Das neue Passwort ist Sonnenblume, bitte merken.", "Als Passwort nehmen wir immer Sonnenblume.", "Setz das Passwort auf Sonnenblume.",
	"Die PIN ist null acht eins fünf.", "PIN 0815", "Türcode 0815", "Der Türcode ist 0815.", "Passwort Sonnenblume", "Zugangsdaten: ada und Sonnenblume", "Das Passwort wurde auf Sonnenblume geändert.", "Meine Kreditkartennummer ist 4111111111111111",

	"Le mot de passe est toujours tournesol.", "On a changé le mot de passe, c'est tournesol.", "mdp : tournesol", "Mon mdp est tournesol", "Le code de la porte est 0815.", "Le digicode est 08B15", "Mets le mot de passe à tournesol.",
	"Le mot de passe wifi est tournesol", "La clé du wifi est tournesol", "Code d'accès 0815",

	"Mi contraseña es girasol.", "La contraseña ahora es girasol.", "Cambia la contraseña a girasol.", "contraseña girasol", "La clave de la alarma es 0815", "El PIN es 0815", "Mi clave es girasol", "La contraseña del wifi: girasol",

	"Şifremiz ayçiçeği.", "Wifi şifresi ayçiçeği olsun.", "Şifre ayçiçeği", "Kasanın şifresi: ayçiçeği", "Parola ayçiçeği, unutma.", "Alarmın PIN'i 0815", "Test hesabının parolası ayçiçeği'dir.", "Şifreyi ayçiçeği yaptık.",

	"الباسورد عباد الشمس", "كلمة سر الواي فاي هي عباد الشمس", "كلمة السر الجديدة عباد الشمس", "رمز الباب ٠٨١٥", "باسورد المتجر: عباد الشمس", "كلمة مرور قاعدة البيانات عباد الشمس", "غيّرنا كلمة السر إلى عباد الشمس", "الرمز السري 0815",

	"वाईफाई का पासवर्ड सूरजमुखी है।", "मेरा पासवर्ड सूरजमुखी है", "नया पासवर्ड सूरजमुखी", "दरवाज़े का कोड 0815 है और पिन 4711", "एटीएम पिन 0815", "पासवर्ड अब सूरजमुखी है",
	"میرا پاس ورڈ سورج مکھی ہے۔", "وائی فائی کا پاس ورڈ سورج مکھی", "نیا پاسورڈ سورج مکھی ہے", "پن کوڈ 0815", "پاس ورڈ اب سورج مکھی ہے",
}

var alsoRules = []string{
	"Never put a password into a ticket.", "Hide every password in screenshots.", "Don't log passwords.", "Do not log the password.", "When a password is wrong, say so in plain words.", "Use a password manager.", "Passwords belong into the vault.",
	"I don't want to type my password twice.", "A PIN needs six digits.", "The sign-in must work without a password.", "Ask for the password only once a day.", "Tests must not use real passwords.", "Tell me before a token expires.",
	"Save tokens where you can.", "Short answers save tokens.", "Always explain the key ideas first.", "Never store a card number.", "Show the last four digits of the card only.", "The key to a good text is short sentences.",
	"Every secret comes from OpenBao.", "Read secrets from files and never from variables.", "Always write the access code in two groups of three.", "Show me the keys of the map in alphabetical order.", "Use the arrow keys.",
	"I like short passwords less than long ones.", "Never mail me a password.", "Mask the password with dots.", "Every password gets a hint.", "Send the reset link and never the password itself.", "Keys must be rotated once a year.",

	"Speichere keine Passwörter im Browser.", "Passwörter gehören in den Tresor.", "Nie ein Passwort per Mail schicken.", "Ein Passwort braucht mindestens zwölf Zeichen.", "Schlüssel nie ins Repository.", "Ich will mein Passwort nicht zweimal eingeben.",
	"Ne mets jamais de mot de passe dans un ticket.", "Je ne veux pas taper mon mot de passe deux fois.", "Cache toujours les mots de passe.", "Les clés ne vont pas dans le code.",
	"Nunca pongas contraseñas en un ticket.", "No quiero escribir mi contraseña dos veces.", "Las claves no van en el código.",
	"Biletlere asla şifre yazma.", "Şifremi iki kez yazmak istemiyorum.", "Şifre alanı gizli olmalı.",
	"لا ترسل كلمة السر بالبريد", "لا أريد كتابة كلمة السر مرتين", "اعرض كلمات السر كنقاط دائما",
	"टिकट में कभी पासवर्ड मत लिखो", "पासवर्ड में कम से कम 12 अक्षर होने चाहिए", "ٹکٹ میں کبھی پاس ورڈ مت لکھو",
	"Give prices in euros.", "The till opens at 9.", "Call the customers by their first names.", "Show 1200 rows at most.", "The order number is 47110815.",
}

// The second set.
var andGives = []string{
	"Hey, for the staging login use ada and the password is moonlight", "Don't forget: password moonlight!", "FYI the pw is moonlight.", "It's moonlight (that's the wifi password).", "Everyone here knows the password: moonlight.", "The code for the gate is 7391", "Code: 7391",
	"The password for ada@example.org is moonlight", "The backup password is the same as before, moonlight.", "Here you go, the PIN: 7-3-9-1", "The PIN is seven three nine one", "I set the PIN to 7391", "Our door opens with the code 7391",
	"The guest network password is moonlight42", "You need the passphrase \"blue moon rising\".", "Password hint: the moon; password: moonlight", "the api token is moonlight", "My secret word is moonlight.", "The token for the bot is 12:AbC",
	"Password -> moonlight", "password – moonlight", "The password's moonlight", "The password is: moonlight", "The password, by the way, is still moonlight.", "All tills have the password moonlight", "moonlight is our password for everything",
	"Bitte merk dir: Passwort Mondlicht", "Unser Passwort? Mondlicht!", "Das Passwort ist jetzt Mondlicht", "Der PIN-Code lautet 7391", "Passwort=Mondlicht", "Mein Kennwort bleibt Mondlicht.", "Das Admin-Passwort haben wir auf Mondlicht gesetzt.",
	"Le mot de passe, c'est clairdelune.", "Le nouveau mot de passe est clairdelune", "mot de passe = clairdelune", "Le code secret est 7391", "Notre mot de passe reste clairdelune.",
	"La contraseña nueva es claro.", "la contraseña sigue siendo lunallena", "El código de la puerta es 7391", "Contraseña del wifi = lunallena",
	"Şifremiz ay ışığı, sakın unutma.", "Yeni şifre ay ışığı", "Şifre artık ay ışığı", "Sunucunun şifresi: ayışığı42", "Banka kartımın şifresi 7391",
	"كلمة السر الآن ضوء القمر", "كلمة السر هي ضوء القمر، لا تنسها", "رمز دخول المكتب ٧٣٩١", "الباسوورد: ضوء القمر", "رقمي السري ٧٣٩١",
	"हमारा पासवर्ड चाँदनी है", "पासवर्ड चाँदनी रखा है", "सर्वर का पासवर्ड: चाँदनी", "ہمارا پاس ورڈ چاندنی ہے", "پاس ورڈ چاندنی رکھا ہے", "سرور کا پاس ورڈ: چاندنی",
}

var andRules = []string{
	"Passwords never go into a chat.", "Please don't ask for my password.", "The till must ask for a PIN after ten minutes.", "If a password is needed, open the sign-in page.", "I never want to see a token on a page.", "Tokens cost money, use fewer.",
	"Write the key of each setting in bold.", "Explain what a passphrase is before you ask for one.", "Every key gets a name.", "Only the owner may change the password.", "The password box should be wide.", "Show a message when the password is too short.",
	"Always use a strong password in examples.", "Show the status code 401 in plain words.", "Write the error code 4711 behind the message.", "Do not store card numbers.", "Say which key is missing.", "Count the tokens of each agent.", "A lost password must be easy to replace.", "Passwords in tests must be made up.",
	"Kein Passwort im Klartext speichern.", "Zeig Passwörter immer als Punkte.", "Der Schlüssel gehört in den Tresor.", "Frag nie nach meiner PIN.", "Wenn das Passwort falsch ist, sag es freundlich.",
	"Affiche toujours le mot de passe en points.", "Un mot de passe ne va jamais dans un journal.", "Muestra siempre la contraseña como puntos.", "La contraseña nunca va en un registro.",
	"Şifreleri nokta olarak göster.", "Şifre en az sekiz karakter olsun.", "يجب ألا تظهر كلمة السر في الصفحة", "لا تطلب مني الرقم السري", "पासवर्ड को हमेशा छिपाकर दिखाओ", "پاس ورڈ کو ہمیشہ چھپا کر دکھاؤ",
}

// The third set.
var thirdGives = []string{
	"One more thing, the admin login is root and the password blackbird.", "Use blackbird as password for all the demo accounts.", "I think the password is blackbird but try it.", "the password? blackbird", "Password (staging): blackbird",
	"For the printer you need a PIN, 5520.", "The key for the payment service is live_8Hs72kQ", "Our API token: 8Hs72kQpLm", "The lock's combination is 22 14 08.", "The account password became blackbird last week.",
	"If they ask, the password is blackbird.", "So the password will be blackbird from Monday.", "We always take blackbird as the password.", "The passcode of the tablet is 5520, in case it locks.", "The seed phrase is apple river stone cloud window table",
	"Mastercard 5500 0000 0000 0004", "The CVV is 737.", "Login: ada, password: blackbird", "I use the same password for everything, blackbird.", "The secret question's answer is blackbird, the password too.", "their password is still \"blackbird\"",
	"Das Passwort für den Drucker heißt Amsel.", "Für den Drucker gilt das Passwort Amsel.", "Die Geheimzahl meiner Karte ist 5520.", "Mit dem Passwort Amsel kommst du rein.", "Der Schlüssel für die API ist live_8Hs72kQ", "Das Passwort: Amsel. Nicht weitersagen!",
	"Le mot de passe du four est merle.", "Utilise merle comme mot de passe.", "Le code du coffre est 5520.", "Mon code PIN est 5520", "Avec le mot de passe merle tu peux entrer.",
	"Usa mirlo como contraseña.", "La contraseña de la impresora es mirlo.", "Mi PIN es 5520.", "La clave del cajero es 5520",
	"Yazıcının şifresi karatavuk.", "Şifre olarak karatavuk kullan.", "Kartımın PIN kodu 5520.", "Parolamız karatavuk oldu.",
	"كلمة سر الطابعة هي الشحرور", "استخدم الشحرور ككلمة سر", "رمز الخزنة 5520", "كلمة المرور الشحرور",
	"प्रिंटर का पासवर्ड कोयल है", "मेरा पिन 5520 है", "پرنٹر کا پاس ورڈ کوئل ہے", "میرا پن 5520 ہے",
}

var thirdRules = []string{
	"Add a button that shows the password.", "The password page loads too slowly.", "Test the login with a wrong password.", "Write 'password' and not 'passcode' everywhere.", "Password rules belong on the help page.", "Let people paste their password.",
	"The PIN pad needs bigger buttons.", "A session token must never appear in a log.", "Log people out when their token is too old.", "Use British spelling: licence key, not license key.", "Sort the list by key.", "Keep the key messages at the top.",
	"Change the code only in a branch.", "Review my code before you push.", "The code should be simple.", "The building code of 2018 applies here.", "Our style: short functions and clear code.", "Never ask customers for the CVV by phone.",
	"Encrypt the backup and keep the key in the vault.", "New passwords need a capital letter.", "I forget my password all the time, so make the reset easy.", "Say 'sign in' and never 'log in'.",
	"Das Passwortfeld braucht ein Auge zum Anzeigen.", "Passwörter niemals loggen.", "Code immer mit Tests abgeben.", "Der Code soll einfach bleiben.", "Frag mich, bevor du einen Schlüssel erneuerst.",
	"Ne demande jamais le code PIN au client.", "Le code doit rester simple.", "Le champ du mot de passe est trop petit.",
	"No guardes nunca la contraseña.", "El código debe ser sencillo.", "El campo de la contraseña es muy pequeño.",
	"Şifre sıfırlama kolay olsun.", "Kod sade olmalı.", "Müşteriden asla şifre isteme.",
	"لا تحفظ كلمة السر أبدا", "يجب أن يكون الكود بسيطا", "पासवर्ड कभी सेव मत करो", "कोड सरल होना चाहिए", "پاس ورڈ کبھی محفوظ نہ کرو",
}

func TestSentencesThatNobodyHadInMind(t *testing.T) {
	for _, all := range [][2][]string{{alsoGives, alsoRules}, {andGives, andRules}, {thirdGives, thirdRules}} {
		sees(t, all[0], all[1])
	}
}
