on run
	set homePath to POSIX path of (path to home folder)
	set enginePath to homePath & "Library/Application Support/HomecraftLauncher/HomecraftEngine"
	set playerName to ""
	set selectedServer to "homecraft.p7z.ru"
	set selectedMemory to "4"
	try
		set saved to read (POSIX file (homePath & "Library/Application Support/HomecraftLauncher/settings.json"))
		set playerName to word 2 of saved
	end try
	repeat
		set serverButtons to {"Из РФ", "Не из РФ", "Проверить статус", "Выход"}
		set chosen to choose from list serverButtons with title "HOMECRAFT · Minecraft 1.21.1" with prompt "Сервер: " & selectedServer & return & "Выберите регион." default items {"Из РФ"}
		if chosen is false or item 1 of chosen is "Выход" then return
		if item 1 of chosen is "Из РФ" then
			set selectedServer to "homecraft.p7z.ru"
		else if item 1 of chosen is "Не из РФ" then
			set selectedServer to "vivo-figurine.tun.ply.gg"
		else
			set the clipboard to selectedServer
			do shell script "/usr/bin/open " & quoted form of "https://millida.net/tools/status-servera"
			display dialog "Адрес сервера скопирован. Вставьте его на странице проверки." buttons {"ОК"} default button "ОК"
			return
		end if
		set answer to display dialog "Ник Minecraft (3–16 символов)" default answer playerName buttons {"Назад", "Играть"} default button "Играть"
		if button returned of answer is "Играть" then
			set playerName to text returned of answer
			if (length of playerName) is less than 3 or (length of playerName) is greater than 16 then
				display alert "Неверный ник. Нужны 3–16 латинских букв, цифр или знаков _."
			else
				do shell script quoted form of enginePath & " --play " & quoted form of playerName & " " & quoted form of selectedServer & " " & selectedMemory & " >/dev/null 2>&1 &"
				return
			end if
		end if
	end repeat
end run
