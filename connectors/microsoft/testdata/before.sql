-- What Agenity wrote before its connectors brought the places of documents (docs/adr/0097), when a person had signed in, chosen a folder
-- and a library of a site, and had both read: registration, connection, what lies there, and what was read of it. {there} is the address
-- of the stand-in, {key} the ID of the renewal token in the vault.
INSERT INTO memory_passages (id,source,readers,nr,place,head,body,terms,size) VALUES (1,1,1,0,'L1-L3','Minutes','# Minutes

We spoke of the oleander.','1 minut | minut spoke oleand',3);
INSERT INTO memory_passages (id,source,readers,nr,place,head,body,terms,size) VALUES (2,2,1,0,'L1-L3','Supply Agreement','# Supply Agreement

The flour costs 41 dirhams.','1 suppli agreement | suppli agreement flour cost 41 dirham',6);
INSERT INTO memory_passages (id,source,readers,nr,place,head,body,terms,size) VALUES (3,3,1,0,'L1-L3','Rent','# Rent

The awning is rented until May.','1 rent | rent awn rent',3);
INSERT INTO memory_readers (id,project,who,passages,size) VALUES (1,'https://git.example.org/ada/shop','mira',3,12);
INSERT INTO memory_readings (source,reading) VALUES (1,X'1F8B08000000000000FF0060009FFF7B22706965636573223A5B7B22706C616365223A224C312D4C33222C2268656164223A224D696E75746573222C22626F6479223A2223204D696E757465735C6E5C6E57652073706F6B65206F6620746865206F6C65616E6465722E227D5D7D0A0300BA5149A560000000');
INSERT INTO memory_readings (source,reading) VALUES (2,X'1F8B08000000000000FF0074008BFF7B22706965636573223A5B7B22706C616365223A224C312D4C33222C2268656164223A22537570706C792041677265656D656E74222C22626F6479223A222320537570706C792041677265656D656E745C6E5C6E54686520666C6F757220636F7374732034312064697268616D732E227D5D7D0A030069A35D8D74000000');
INSERT INTO memory_readings (source,reading) VALUES (3,X'1F8B08000000000000FF0060009FFF7B22706965636573223A5B7B22706C616365223A224C312D4C33222C2268656164223A2252656E74222C22626F6479223A22232052656E745C6E5C6E5468652061776E696E672069732072656E74656420756E74696C204D61792E227D5D7D0A03006923093C60000000');
INSERT INTO memory_relations (id,source,readers,kind,place,quote,target,target_place,holds_from,holds_until,made_by,state,page) VALUES (1,1,1,'called','L1-L3','Minutes','name:minutes','','','','rule:name','checked',0);
INSERT INTO memory_relations (id,source,readers,kind,place,quote,target,target_place,holds_from,holds_until,made_by,state,page) VALUES (2,2,1,'called','L1-L3','Supply Agreement','name:supply%20agreement','','','','rule:name','checked',0);
INSERT INTO memory_relations (id,source,readers,kind,place,quote,target,target_place,holds_from,holds_until,made_by,state,page) VALUES (3,3,1,'called','L1-L3','Rent','name:rent','','','','rule:name','checked',0);
INSERT INTO memory_sources (id,project,address,readers,kind,title,link,version,sum,language,changed,learned) VALUES (1,'https://git.example.org/ada/shop','document:microsoft/d/2',1,'text','Minutes','https://files.example.com/d/2','82716aaipCy+meZj2Q/TR3QBMrM=','82716aaipCy+meZj2Q/TR3QBMrM=','en','2026-12-01 08:00:04 +0000 UTC','2027-01-02 07:40:34.028874 +0000 UTC');
INSERT INTO memory_sources (id,project,address,readers,kind,title,link,version,sum,language,changed,learned) VALUES (2,'https://git.example.org/ada/shop','document:microsoft/d/1',1,'text','Supply Agreement','https://files.example.com/d/1','D/harS5+PvL5gHl7P52QvB2MOlY=','D/harS5+PvL5gHl7P52QvB2MOlY=','en','2026-12-01 08:00:03 +0000 UTC','2027-01-02 07:40:34.028788 +0000 UTC');
INSERT INTO memory_sources (id,project,address,readers,kind,title,link,version,sum,language,changed,learned) VALUES (3,'https://git.example.org/ada/shop','document:microsoft/s/3',1,'text','Rent','https://files.example.com/s/3','cR3m1S2wbwzBKrv1JJViqfTem7M=','cR3m1S2wbwzBKrv1JJViqfTem7M=','en','2026-12-01 08:00:06 +0000 UTC','2027-01-02 07:40:34.047898 +0000 UTC');
INSERT INTO memory_states (project,nr) VALUES ('https://git.example.org/ada/shop',3);
INSERT INTO memory_words (readers,word,n) VALUES (1,'41',1);
INSERT INTO memory_words (readers,word,n) VALUES (1,'agreement',1);
INSERT INTO memory_words (readers,word,n) VALUES (1,'awn',1);
INSERT INTO memory_words (readers,word,n) VALUES (1,'cost',1);
INSERT INTO memory_words (readers,word,n) VALUES (1,'dirham',1);
INSERT INTO memory_words (readers,word,n) VALUES (1,'flour',1);
INSERT INTO memory_words (readers,word,n) VALUES (1,'minut',1);
INSERT INTO memory_words (readers,word,n) VALUES (1,'oleand',1);
INSERT INTO memory_words (readers,word,n) VALUES (1,'rent',1);
INSERT INTO memory_words (readers,word,n) VALUES (1,'spoke',1);
INSERT INTO memory_words (readers,word,n) VALUES (1,'suppli',1);
INSERT INTO memory_words (readers,word,n) VALUES (1,'|',3);
INSERT INTO source_connections (id,since,body) VALUES ('XMX2LZUHFWG4',1798875633921,'{"person":"mira","kind":"microsoft","ask":{"client":"11111111-2222-3333-4444-555555555555","tenant":"bakery.example","sites":true},"account":{"key":"house/id-mira","name":"mira@example.com"},"token":"{key}","read":"2027-01-02T15:40:33.921348018+08:00","rules":"12","feeds":{"d":{"mark":"{there}/v1.0/drives/d/root/delta?token=6.0.0","complete":"2027-01-02T15:40:33.921348018+08:00"},"s":{"mark":"{there}/v1.0/drives/s/root/delta?token=6.0.0","complete":"2027-01-02T15:40:33.921348018+08:00"}},"places":[{"id":"T5NGWPOVD6ZU","project":"https://git.example.org/ada/shop","drive":"d","folder":"work","title":"Work","url":"https://files.example.com/d/work"},{"id":"B3V6PTOUHJYQ","project":"https://git.example.org/ada/shop","drive":"s","top":"s-top","title":""}]}');
INSERT INTO source_items (place,item,drive,parent,name,url,sum,learned,size,changed,folder) VALUES ('T5NGWPOVD6ZU','1','d','work','Supply Agreement.md','https://files.example.com/d/1','D/harS5+PvL5gHl7P52QvB2MOlY=','D/harS5+PvL5gHl7P52QvB2MOlY=',47,1796112003000,0);
INSERT INTO source_items (place,item,drive,parent,name,url,sum,learned,size,changed,folder) VALUES ('T5NGWPOVD6ZU','2','d','work','minutes.md','https://files.example.com/d/2','82716aaipCy+meZj2Q/TR3QBMrM=','82716aaipCy+meZj2Q/TR3QBMrM=',36,1796112004000,0);
INSERT INTO source_items (place,item,drive,parent,name,url,sum,learned,size,changed,folder) VALUES ('B3V6PTOUHJYQ','3','s','s-top','Rent.md','https://files.example.com/s/3','cR3m1S2wbwzBKrv1JJViqfTem7M=','cR3m1S2wbwzBKrv1JJViqfTem7M=',39,1796112006000,0);
INSERT INTO source_registrations (kind,body) VALUES ('microsoft','{"client":"11111111-2222-3333-4444-555555555555","tenant":"bakery.example"}');
